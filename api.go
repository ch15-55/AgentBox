package main

import (
	"context"
	"encoding/json"
	"github.com/moby/moby/client"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"gorm.io/gorm"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var events = promauto.NewCounterVec(prometheus.CounterOpts{Name: "agentbox_events_total", Help: "Outcomes"}, []string{"event"})
var latency = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "agentbox_seconds", Help: "Operation duration", Buckets: prometheus.ExponentialBuckets(.001, 2, 16)}, []string{"op"})
var states = promauto.NewGaugeVec(prometheus.GaugeOpts{Name: "agentbox_pool", Help: "Container counts and cumulative acquisitions"}, []string{"state"})

func observe(op string, t time.Time) { latency.WithLabelValues(op).Observe(time.Since(t).Seconds()) }
func reply(w http.ResponseWriter, v any) {
	if e := json.NewEncoder(w).Encode(v); e != nil {
		slog.Warn("response interrupted")
	}
}
func fail(w http.ResponseWriter, n int, code string) {
	w.WriteHeader(n)
	reply(w, map[string]string{"code": code, "message": strings.ReplaceAll(code, "_", " "), "request_id": w.Header().Get("X-Request-ID")})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	return json.NewDecoder(http.MaxBytesReader(w, r.Body, int64(cfg.Code*6+1024))).Decode(v) == nil
}
func health(parent context.Context) map[string]bool {
	ctx, c := context.WithTimeout(parent, 3*time.Second)
	defer c()
	sql, e := db.DB()
	_, im := engine.ImageInspect(ctx, image)
	_, d := engine.Ping(ctx, client.PingOptions{})
	return map[string]bool{"docker": d == nil, "runner": im == nil, "mysql": e == nil && sql.PingContext(ctx) == nil, "redis": cache.Ping(ctx).Err() == nil}
}
func list(owner string) ([]Session, map[string]int, map[string]string) {
	p.Lock()
	defer p.Unlock()
	ss := []Session{}
	ids := map[string]string{}
	for _, b := range p.all {
		if p.find(owner, b.ID) != nil {
			ss = append(ss, b.Session)
			ids[b.ID] = b.cid
		}
	}
	sort.Slice(ss, func(i, j int) bool { return ss[i].CreatedAt.After(ss[j].CreatedAt) })
	return ss, p.counts(), ids
}
func dashboard(w http.ResponseWriter, r *http.Request, k APIKey) {
	ss, m, ids := list(k.Owner)
	var recent []Execution
	var times []int64
	var ok int64
	q := db.Model(&Execution{}).Where("owner=?", k.Owner)
	if q.Session(&gorm.Session{}).Order("created_at desc").Limit(15).Find(&recent).Error != nil {
		fail(w, 503, "INTERNAL_ERROR")
		return
	}
	q = q.Where("created_at>=?", time.Now().UTC().Truncate(24*time.Hour))
	if q.Session(&gorm.Session{}).Order("duration").Pluck("duration", &times).Error != nil || q.Where("status=?", "completed").Count(&ok).Error != nil {
		fail(w, 503, "INTERNAL_ERROR")
		return
	}
	pct := func(n int) any {
		if len(times) == 0 {
			return nil
		}
		return times[(len(times)*n-1)/100]
	}
	var success any
	if len(times) > 0 {
		success = float64(ok) * 100 / float64(len(times))
	}
	resources := []map[string]uint64{}
	ctx, c := context.WithTimeout(r.Context(), 3*time.Second)
	defer c()
	usage := map[string]map[string]uint64{}
	for sid, cid := range ids {
		if s := stats(ctx, cid); s != nil {
			resources = append(resources, s)
			usage[sid] = s
		}
	}
	var changes []transition
	if k.Scope == "admin" {
		p.Lock()
		changes = append(changes, p.changes...)
		p.Unlock()
	}
	reply(w, map[string]any{"changes": changes, "session_resources": usage, "sessions": ss, "pool": m, "recent": recent, "today": len(times), "success": success, "p50": pct(50), "p95": pct(95), "p99": pct(99), "resources": resources, "limits": cfg, "health": health(r.Context()), "version": "0.2.0"})
}

var ownerPattern = regexp.MustCompile("^[a-z0-9_-]{1,32}$")

func api(w http.ResponseWriter, r *http.Request) {
	t := time.Now()
	defer observe("http", t)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Request-ID", id())
	defer func() {
		if recover() != nil {
			slog.Error("handler panic")
			fail(w, 500, "INTERNAL_ERROR")
		}
	}()
	k, ok := auth(w, r)
	if !ok {
		return
	}
	path := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/v1/"), "/"), "/")
	var key, sub string
	if len(path) > 1 {
		key = path[1]
	}
	if len(path) > 2 {
		sub = path[2]
	}
	detail := path[0] == "sessions" && (r.Method == "GET" || r.Method == "DELETE") || path[0] == "executions" && r.Method == "GET" || path[0] == "api-keys" && r.Method == "DELETE"
	action := r.Method == "POST" && (path[0] == "sessions" && (sub == "executions" || sub == "execute-stream") || path[0] == "executions" && sub == "cancel")
	if len(path) > 3 || len(path) == 3 && !action || len(path) == 2 && !detail {
		fail(w, 404, "NOT_FOUND")
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	offset := (max(1, min(page, 100000)) - 1) * 100
	switch r.Method + " " + path[0] {
	case "GET dashboard":
		dashboard(w, r, k)
		return
	case "GET usage":
		var u struct{ Calls, Bytes, Duration int64 }
		if db.Model(&UsageRecord{}).Where("owner=?", k.Owner).Select("count(*) calls,coalesce(sum(bytes),0) bytes,coalesce(sum(duration),0) duration").Scan(&u).Error == nil {
			reply(w, u)
			return
		}
	case "GET executions":
		q := db.Where("owner=?", k.Owner)
		if key != "" {
			var x Execution
			if q.Where("id=?", key).First(&x).Error != nil {
				fail(w, 404, "EXECUTION_NOT_FOUND")
				return
			}
			reply(w, x)
			return
		}
		var xs []Execution
		if q.Order("created_at desc").Offset(offset).Limit(100).Find(&xs).Error == nil {
			reply(w, xs)
			return
		}
	case "POST executions":
		p.Lock()
		j, ok := p.tasks[key]
		p.Unlock()
		if !ok || j.owner != k.Owner || sub != "cancel" {
			fail(w, 404, "EXECUTION_NOT_FOUND")
			return
		}
		j.cancel()
		reply(w, true)
		return
	case "GET api-keys":
		var keys []APIKey
		if db.Order("created_at desc").Offset(offset).Limit(100).Find(&keys).Error == nil {
			reply(w, keys)
			return
		}
	case "POST api-keys":
		var v struct {
			Owner, Scope string
			Hours        int
		}
		if !decode(w, r, &v) || len(v.Owner) > 32 || v.Hours < 0 || v.Hours > 87600 {
			fail(w, 400, "INVALID_ARGUMENT")
			return
		}
		if v.Scope == "" {
			v.Scope = "execute"
		}
		if v.Scope != "execute" && v.Scope != "read" {
			fail(w, 400, "INVALID_ARGUMENT")
			return
		}
		if v.Owner == "" {
			v.Owner = k.Owner
		}
		if !ownerPattern.MatchString(v.Owner) {
			fail(w, 400, "INVALID_ARGUMENT")
			return
		}
		raw := id() + id()
		a := APIKey{ID: id(), Owner: v.Owner, Scope: v.Scope, Hash: digest(raw)}
		if v.Hours > 0 {
			t := time.Now().UTC().Add(time.Duration(v.Hours) * time.Hour)
			a.Expires = &t
		}
		if db.FirstOrCreate(&User{ID: v.Owner}, "id=?", v.Owner).Error == nil && db.Create(&a).Error == nil {
			reply(w, map[string]string{"key": raw, "id": a.ID})
			return
		}
	case "DELETE api-keys":
		if key == "bootstrap" || key == "" {
			fail(w, 403, "FORBIDDEN")
			return
		}
		if db.Model(&APIKey{}).Where("id=?", key).Update("revoked", time.Now().UTC()).Error == nil {
			reply(w, true)
			return
		}
	case "POST sessions", "GET sessions", "DELETE sessions":
		if key == "" && r.Method == "GET" {
			ss, _, _ := list(k.Owner)
			reply(w, ss)
			return
		}
		if key == "" && r.Method == "POST" {
			b, e := p.acquire(r.Context(), k.Owner)
			if e != nil {
				fail(w, 503, e.Error())
				return
			}
			p.Lock()
			s := b.Session
			p.Unlock()
			if db.Create(&s).Error != nil || r.Context().Err() != nil {
				p.Lock()
				p.destroy(b)
				p.Unlock()
				fail(w, 503, "AUDIT_UNAVAILABLE")
				return
			}
			if err := json.NewEncoder(w).Encode(s); err != nil {
				p.Lock()
				p.destroy(b)
				p.Unlock()
			}
			return
		}
		p.Lock()
		b := p.find(k.Owner, key)
		if b == nil {
			p.Unlock()
			fail(w, 404, "SESSION_NOT_FOUND")
			return
		}
		s := b.Session
		if r.Method == "DELETE" {
			p.destroy(b)
			p.Unlock()
			reply(w, true)
			return
		}
		p.Unlock()
		if r.Method == "GET" {
			raw, _ := json.Marshal(s)
			if cache.Set(r.Context(), "ab:session:"+s.ID, raw, 30*time.Second).Err() != nil {
				slog.Warn("cache unavailable")
			}
			reply(w, map[string]any{"session": s, "resources": stats(r.Context(), b.cid)})
			return
		}
		if sub == "executions" || sub == "execute-stream" {
			execute(w, r, b, sub == "execute-stream")
			return
		}
		fail(w, 404, "NOT_FOUND")
		return
	default:
		fail(w, 404, "NOT_FOUND")
		return
	}
	fail(w, 503, "INTERNAL_ERROR")
}
