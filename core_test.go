package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func fresh() *pool {
	return &pool{root: context.Background(), all: map[string]*box{}, tasks: map[string]task{}}
}
func TestClaim(t *testing.T) {
	p := fresh()
	b := p.reserve("")
	b.move("Ready")
	b.Active = time.Now()
	var wg sync.WaitGroup
	found := make(chan string, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if a, _, _ := p.claim(id()); a != nil {
				found <- a.ID
			}
		}()
	}
	wg.Wait()
	close(found)
	seen := map[string]bool{}
	for k := range found {
		if seen[k] {
			t.Fatal("duplicate")
		}
		seen[k] = true
	}
	if !seen[b.ID] || len(seen) != 1+cfg.CreateConcurrency {
		t.Fatal(len(seen))
	}
	for i := 0; i < 100; i++ {
		if a := p.reserve(id()); a != nil {
			a.move("Ready")
		}
	}
	if len(p.all) > cfg.MaxTotal {
		t.Fatal("capacity")
	}
}
func TestState(t *testing.T) {
	b := box{}
	b.Status = "Creating"
	for _, s := range []string{"Ready", "Bound", "Running", "Bound", "Running", "Broken", "Destroying", "Retry", "Destroying", "Destroyed"} {
		b.move(s)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("reused")
		}
	}()
	b.move("Running")
}
func TestQueueAndDelete(t *testing.T) {
	start := runtime.NumGoroutine()
	p := fresh()
	b := p.reserve("me")
	b.move("Ready")
	b.Active = time.Now()
	b.move("Bound")
	b.Active = time.Now()
	b.Expires = time.Now().Add(cfg.Life)
	if p.find("other", b.ID) != nil || expired(b, time.Now()) {
		t.Fatal("access or ttl")
	}
	if !expired(b, b.Active.Add(cfg.Idle)) {
		t.Fatal("idle")
	}
	b.move("Running")
	if expired(b, b.Active.Add(cfg.Idle)) || !expired(b, b.Expires) {
		t.Fatal("life")
	}
	var waits []context.Context
	var releases []func()
	for i := 0; i <= cfg.Queue; i++ {
		ctx, f, ok := p.enqueue(context.Background(), b, id())
		if !ok {
			t.Fatal(i)
		}
		waits = append(waits, ctx)
		releases = append(releases, f)
	}
	if _, _, ok := p.enqueue(context.Background(), b, id()); ok {
		t.Fatal("unbounded")
	}
	releases[1]()
	if waits[0].Err() != nil {
		t.Fatal("cancelled peer")
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); p.Lock(); p.destroy(b); p.Unlock() }()
	}
	wg.Wait()
	p.wg.Wait()
	for i, ctx := range waits {
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("leak")
		}
		if i != 1 {
			releases[i]()
		}
	}
	if len(p.all)+len(p.tasks) != 0 || runtime.NumGoroutine() > start+10 {
		t.Fatal("leak")
	}
}
func TestProtocol(t *testing.T) {
	q := Frame{1, "r", "x", "s", "execute", "", 1}
	frame := func(k, d string) string {
		f := q
		f.Kind = k
		f.Data = d
		v, _ := json.Marshal(f)
		return string(v) + "\n"
	}
	a := frame("started", "")
	z := frame("completed", "completed")
	for input, want := range map[string]string{a + z: "completed", a: "runner_exit", "invalid\n": "protocol_error", z: "protocol_error", a + frame("stdout", "中文"): "output_limit", a + frame("result", "ok") + z: "completed", a + strings.Replace(z, "completed", "bad", 1): "protocol_error"} {
		if got := receive(bufio.NewScanner(strings.NewReader(input)), q, func(string, string) bool { return true }, 5); got != want {
			t.Fatal(got, want)
		}
	}
}
func TestLimits(t *testing.T) {
	h := host()
	if !h.ReadonlyRootfs || h.Privileged || h.NetworkMode != "none" || h.Memory != 256<<20 || *h.PidsLimit != 32 || h.NanoCPUs != 500000000 || len(h.Binds) != 0 {
		t.Fatal("unsafe")
	}
	m := labels(id(), "now")
	if !owned(m) {
		t.Fatal("ownership")
	}
	m["sandbox_id"] = id()
	if owned(m) {
		t.Fatal("signature")
	}
	now := time.Now()
	if valid(APIKey{Expires: &now}, now) || valid(APIKey{Revoked: &now}, now) || !valid(APIKey{}, now) {
		t.Fatal("key")
	}
}
func TestSSE(t *testing.T) {
	// 没有截止时间能力的 writer 不应假装成功推送。
	if event(httptest.NewRecorder(), "heartbeat", "x", "") {
		t.Fatal("no deadline support")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { event(w, "stdout", "x", "中\n文") }))
	defer s.Close()
	r, e := http.Get(s.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer closeResource(r.Body)
	v, e := io.ReadAll(r.Body)
	if e != nil || !strings.Contains(string(v), "中\\n文") || !strings.HasSuffix(string(v), "\n\n") {
		t.Fatal(string(v))
	}
}

func TestHTTPQueueFull(t *testing.T) {
	owner := id()
	b := &box{Session: Session{ID: id(), Owner: owner, Status: "Running"}, queued: cfg.Queue + 1}
	p.all[b.ID] = b
	defer delete(p.all, b.ID)
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"code":"x=1"}`))
	w := httptest.NewRecorder()
	execute(w, req, b, false)
	if w.Code != 409 || !strings.Contains(w.Body.String(), "QUEUE_FULL") || len(p.tasks) != 0 {
		t.Fatal(w.Code, w.Body)
	}
}
func BenchmarkFrame(b *testing.B) {
	f := Frame{1, "r", "x", "s", "started", "", 1}
	a, _ := json.Marshal(f)
	f.Kind = "completed"
	f.Data = "completed"
	z, _ := json.Marshal(f)
	s := string(a) + "\n" + string(z) + "\n"
	for b.Loop() {
		receive(bufio.NewScanner(strings.NewReader(s)), f, nil, 100)
	}
}
