package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

type Session struct {
	ID                                    string `gorm:"primaryKey;size:32"`
	Owner                                 string `gorm:"size:32;index"`
	Status                                string
	CreatedAt, UpdatedAt, Active, Expires time.Time
	Warm                                  bool
	Runs                                  int
}
type transition struct {
	ID                uint64
	Sandbox, From, To string
	At                time.Time
}
type box struct {
	manager *pool
	runtimeBox
	Session
	life   context.Context
	cancel context.CancelFunc
	gate   chan struct{}
	queued int
	order  []string
	turns  map[string]chan struct{}
}
type pool struct {
	sync.Mutex
	all          map[string]*box
	tasks        map[string]task
	wg           sync.WaitGroup
	hits, misses int
	serial       uint64
	changes      []transition
	refill       chan struct{}
	root         context.Context
}

var errUserCancel = errors.New("cancel_requested")
var errSessionClosed = errors.New("session_closed")

type task struct {
	owner  string
	cancel context.CancelFunc
}

var p = pool{refill: make(chan struct{}, 1), all: map[string]*box{}, tasks: map[string]task{}}
var edges = map[string][]string{"Creating": {"Ready", "Destroying"}, "Ready": {"Bound", "Destroying"}, "Bound": {"Running", "Destroying"}, "Running": {"Bound", "Broken", "Destroying"}, "Broken": {"Destroying"}, "Destroying": {"Destroyed", "Retry"}, "Retry": {"Destroying"}}

// 状态转换及预约统一由池锁保护。销毁成功后才归还名额。
func (b *box) move(next string) {
	for _, v := range edges[b.Status] {
		if next == v {
			// 记录状态边，保留最近 64 条。只在持有池锁时写入。
			if m := b.manager; m != nil {
				m.serial++
				if len(m.changes) == 64 {
					copy(m.changes, m.changes[1:])
					m.changes = m.changes[:63]
				}
				m.changes = append(m.changes, transition{m.serial, b.ID[:12], b.Status, next, time.Now().UTC()})
			}
			b.Status = next
			return
		}
	}
	panic("invalid transition " + b.Status + " -> " + next)
}
func (p *pool) counts() map[string]int {
	m := map[string]int{"Total": len(p.all), "Hits": p.hits, "Misses": p.misses, "Max": cfg.MaxTotal, "Ready": 0, "Creating": 0, "Bound": 0, "Running": 0, "Destroying": 0, "Active": 0, "Retry": 0, "Queued": 0}
	for _, b := range p.all {
		m[b.Status]++
		m["Queued"] += b.queued
		if b.Status == "Running" {
			m["Queued"]--
		}
		if b.Status == "Running" || b.Status == "Bound" {
			m["Active"]++
		}
	}
	return m
}
func (p *pool) reserve(owner string) *box {
	m := p.counts()
	if p.root.Err() != nil || m["Total"] >= cfg.MaxTotal || m["Creating"] >= cfg.CreateConcurrency {
		return nil
	}
	if owner == "" && m["Ready"]+m["Creating"] >= cfg.MinIdle {
		return nil
	}
	ctx, c := context.WithCancel(p.root)
	b := &box{manager: p, Session: Session{ID: id(), Owner: owner, Status: "Creating", CreatedAt: time.Now().UTC()}, life: ctx, cancel: c, gate: make(chan struct{}, 1)}
	p.all[b.ID] = b
	return b
}
func (p *pool) destroy(b *box) {
	if b.Status == "Destroying" || b.Status == "Destroyed" {
		return
	}
	b.cancel()
	b.move("Destroying")
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		start := time.Now()
		e := b.remove()
		observe("destroy", start)
		p.Lock()
		if e != nil {
			b.move("Retry")
			events.WithLabelValues("destroy_failed").Inc()
			slog.Error("remove failed", "sandbox_id", b.ID)
		} else {
			b.move("Destroyed")
			delete(p.all, b.ID)
		}
		s := b.Session
		p.Unlock()
		if s.Owner != "" && db != nil {
			if err := db.Model(&Session{}).Where("id=?", s.ID).Updates(map[string]any{"status": s.Status, "active": s.Active, "runs": s.Runs}).Error; err != nil {
				slog.Error("session audit failed")
			}
		}
	}()
}
func (p *pool) create(ctx context.Context, b *box) bool {
	t := time.Now()
	limit, c := context.WithTimeout(ctx, cfg.StartupTimeout)
	defer c()
	e := b.start(limit, b.ID)
	observe("runner_ready", t)
	p.Lock()
	defer p.Unlock()
	if e != nil || limit.Err() != nil || b.life.Err() != nil {
		events.WithLabelValues("create_failed").Inc()
		slog.Warn("create failed", "reason", e)
		p.destroy(b)
		return false
	}
	b.move("Ready")
	b.Active = time.Now().UTC()
	if b.Owner == "" {
		observe("replenish", t)
	}
	return true
}
func (p *pool) claim(owner string) (*box, bool, error) {
	p.Lock()
	defer p.Unlock()
	n := 0
	var ready *box
	for _, b := range p.all {
		if b.Owner == owner && b.Status != "Destroying" && b.Status != "Retry" {
			n++
		}
		if b.Status == "Ready" && b.Owner == "" && !expired(b, time.Now()) {
			ready = b
		}
	}
	if n >= cfg.Quota {
		return nil, false, errors.New("QUOTA_EXCEEDED")
	}
	if ready != nil {
		ready.Owner = owner
		ready.Warm = true
		return ready, true, nil
	}
	return p.reserve(owner), false, nil
}
func (p *pool) acquire(parent context.Context, owner string) (*box, error) {
	t := time.Now()
	ctx, c := context.WithTimeout(parent, cfg.AcquireTimeout)
	defer c()
	for ctx.Err() == nil && p.root.Err() == nil {
		b, warm, e := p.claim(owner)
		if e != nil {
			return nil, e
		}
		if b == nil {
			select {
			case <-ctx.Done():
			case <-time.After(40 * time.Millisecond):
			}
			continue
		}
		if !warm && !p.create(ctx, b) {
			return nil, errors.New("RUNNER_UNAVAILABLE")
		}
		good := !warm || b.health() == "ok"
		p.Lock()
		if b.Status != "Ready" || ctx.Err() != nil || !good || b.life.Err() != nil {
			p.destroy(b)
			p.Unlock()
			continue
		}
		if warm {
			p.hits++
			select {
			case p.refill <- struct{}{}:
			default:
			}
			observe("warm", t)
		} else {
			p.misses++
			observe("cold", t)
		}
		b.move("Bound")
		b.CreatedAt = time.Now().UTC()
		b.Active = b.CreatedAt
		b.Expires = b.Active.Add(cfg.Life)
		p.Unlock()
		return b, nil
	}
	return nil, errors.New("CAPACITY_EXCEEDED")
}
func expired(b *box, now time.Time) bool {
	return b.Status == "Ready" && b.Owner == "" && now.Sub(b.Active) >= cfg.ContainerMaxIdleTime ||
		(b.Status == "Bound" || b.Status == "Running") && (!now.Before(b.Expires) || b.Status == "Bound" && b.queued == 0 && now.Sub(b.Active) >= cfg.Idle)
}
func (p *pool) maintain() {
	tick := time.NewTicker(cfg.ReplenishInterval)
	defer tick.Stop()
	for {
		p.Lock()
		var check []*box
		for _, b := range p.all {
			if expired(b, time.Now()) || b.Status == "Retry" {
				p.destroy(b)
			} else if b.Status == "Ready" || b.Status == "Bound" {
				check = append(check, b)
			}
		}
		for {
			b := p.reserve("")
			if b == nil {
				break
			}
			p.wg.Add(1)
			go func() { defer p.wg.Done(); p.create(p.root, b) }()
		}
		p.Unlock()
		for _, b := range check {
			if h := b.health(); h != "ok" && h != "unavailable" {
				p.Lock()
				if b.Status == "Ready" || b.Status == "Bound" {
					p.destroy(b)
				}
				p.Unlock()
			}
		}
		select {
		case <-tick.C:
		case <-p.refill:
		case <-p.root.Done():
			return
		}
	}
}
func (p *pool) find(owner, key string) *box {
	b := p.all[key]
	if b != nil && b.Owner == owner && (b.Status == "Bound" || b.Status == "Running") {
		return b
	}
	return nil
}

// 等待者只持有自己的取消函数；只有取得令牌的请求可以触碰解释器。
func (p *pool) enqueue(ctx context.Context, b *box, x string) (context.Context, func(), bool) {
	p.Lock()
	defer p.Unlock()
	if p.find(b.Owner, b.ID) == nil || b.queued >= cfg.Queue+1 {
		return nil, nil, false
	}
	run, cause := context.WithCancelCause(ctx)
	c := func() { cause(errUserCancel) }
	stop := context.AfterFunc(b.life, func() { cause(errSessionClosed) })
	// 先登记 FIFO 顺序，防止后到任务因数据库响应更快而插队。
	if b.turns == nil {
		b.turns = make(map[string]chan struct{})
	}
	b.turns[x] = make(chan struct{})
	b.order = append(b.order, x)
	if len(b.order) == 1 {
		close(b.turns[x])
	}
	p.tasks[x] = task{b.Owner, c}
	b.queued++
	return run, func() {
		stop()
		c()
		p.Lock()
		delete(p.tasks, x)
		delete(b.turns, x)
		for i, k := range b.order {
			if k == x {
				b.order = append(b.order[:i], b.order[i+1:]...)
				if i == 0 && len(b.order) > 0 {
					close(b.turns[b.order[0]])
				}
				break
			}
		}
		b.queued--
		p.Unlock()
	}, true
}
