package main

import (
	"context"
	"github.com/moby/moby/client"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRealRunner(t *testing.T) {
	if os.Getenv("AGENTBOX_DOCKER_TEST") != "1" {
		t.Skip("set AGENTBOX_DOCKER_TEST=1 on a local development engine")
	}
	old := secret
	secret = id()
	defer func() { secret = old }()
	var err error
	engine, err = client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer closeResource(engine)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	local := fresh()
	local.root = ctx
	b, err := local.acquire(ctx, "unit")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		local.Lock()
		local.destroy(b)
		local.Unlock()
		local.wg.Wait()
		if len(local.all) > 0 {
			t.Error("cleanup")
		}
	}()
	if b.health() != "ok" || stats(ctx, b.cid) == nil {
		t.Fatal("unhealthy")
	}
	var buf strings.Builder
	for _, code := range []string{"x=75", "print(x*2)"} {
		if got := b.run(ctx, Frame{1, id(), id(), b.ID, "execute", code, 1}, func(_, s string) bool { buf.WriteString(s); return true }); got != "completed" {
			t.Fatal(got)
		}
	}
	if buf.String() != "150\n" {
		t.Fatal(buf.String())
	}
	sub, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	got := b.run(sub, Frame{1, id(), id(), b.ID, "execute", "import time; time.sleep(1)", 1}, func(_, s string) bool { return true })
	if got == "completed" || sub.Err() == nil {
		t.Fatal("timeout")
	}
	if err := reconcile(ctx); err != nil || b.health() != "container_missing" {
		t.Fatal("startup reconciliation", err)
	}
}
func TestFIFO(t *testing.T) {
	q := fresh()
	b := q.reserve("me")
	b.move("Ready")
	b.move("Bound")
	_, a, _ := q.enqueue(q.root, b, "1")
	_, c, _ := q.enqueue(q.root, b, "2")
	_, d, _ := q.enqueue(q.root, b, "3")
	c()
	select {
	case <-b.turns["3"]:
		t.Fatal("cut in line")
	default:
	}
	a()
	select {
	case <-b.turns["3"]:
	case <-time.After(time.Second):
		t.Fatal("blocked")
	}
	d()
	b.cancel()
}
func TestConfig(t *testing.T) {
	old := cfg
	defer func() { cfg = old }()
	t.Setenv("AB_ENABLED", "false")
	t.Setenv("AB_TIMEOUT", "3s")
	if configure() != nil || cfg.MinIdle != 0 || cfg.Timeout != 3*time.Second {
		t.Fatal("override")
	}
	t.Setenv("AB_MAXTOTAL", "-1")
	if configure() == nil {
		t.Fatal("invalid")
	}
}
func TestErrors(t *testing.T) {
	r := httptest.NewRecorder()
	r.Header().Set("X-Request-ID", "r")
	fail(r, 403, "FORBIDDEN")
	if r.Code != 403 || !strings.Contains(r.Body.String(), "FORBIDDEN") {
		t.Fatal(r.Body)
	}
}

func TestConfigFile(t *testing.T) {
	old := cfg
	defer func() { cfg = old }()
	t.Chdir(t.TempDir())
	t.Setenv("AB_MAXTOTAL", "12")
	if e := os.WriteFile("config.yaml", []byte("maxtotal: 8\nminidle: 3\ntimeout: 7s\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := configure(); e != nil || cfg.MaxTotal != 12 || cfg.MinIdle != 3 || cfg.Timeout != 7*time.Second {
		t.Fatal(e, cfg)
	}
	t.Setenv("AB_MAXTOTAL", "bad")
	if configure() == nil {
		t.Fatal("invalid override accepted")
	}
	if e := os.WriteFile("config.yaml", []byte("memorymib: invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if configure() == nil {
		t.Fatal("malformed config accepted")
	}
}
