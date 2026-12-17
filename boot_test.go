package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestBootAndDrain(t *testing.T) {
	if os.Getenv("AGENTBOX_BOOT_TEST") != "1" {
		t.Skip("use scripts/coverage.py for the disposable stack")
	}
	if !strings.HasPrefix(env("LISTEN"), "127.0.0.1:") || env("DB_HOST") == "127.0.0.1:13316" {
		t.Fatal("requires isolated stack")
	}
	old, orig := cfg, secret
	defer func() { cfg = old; secret = orig; db = nil }()
	t.Setenv("AB_PROFILE", "1")
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { defer close(stopped); serve(ctx) }()
	defer func() {
		cancel()
		select {
		case <-stopped:
		case <-time.After(30 * time.Second):
			t.Fatal("shutdown failed")
		}
	}()
	base := "http://" + os.Getenv("LISTEN")
	cl := &http.Client{Timeout: 4 * time.Second}
	for i := 0; i < 100; i++ {
		r, e := cl.Get(base + "/healthz")
		if e == nil {
			closeResource(r.Body)
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	do := func(method, path, key string, status int) string {
		r, e := http.NewRequest(method, base+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		resp, e := cl.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer closeResource(resp.Body)
		data, e := io.ReadAll(resp.Body)
		if e != nil || resp.StatusCode != status {
			t.Fatal(path, resp.StatusCode, e)
		}
		return string(data)
	}
	if !strings.Contains(do("GET", "/readyz", "", 200), "mysql") {
		t.Fatal("readiness")
	}
	do("GET", "/openapi.yaml", "", 200)
	do("GET", "/debug/pprof/", "", 401)
	key := env("ADMIN_KEY")
	do("GET", "/debug/pprof/goroutine", key, 200)
	do("GET", "/debug/pprof/profile?seconds=1", key, 200)
	var s Session
	if json.Unmarshal([]byte(do("POST", "/api/v1/sessions", key, 200)), &s) != nil || s.ID == "" {
		t.Fatal("create session")
	}
	if !strings.Contains(do("GET", "/metrics", "", 200), `agentbox_pool{state="Active"} 1`) {
		t.Fatal("metric mismatch")
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		t.Fatal("drain")
	}
	if len(p.all) != 0 || len(p.tasks) != 0 {
		t.Fatal("resource leak")
	}
}
