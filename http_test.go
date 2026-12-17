package main

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/moby/moby/client"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// 只在项目的开发数据源上显式启用。测试控制面有独立的实例签名，不对账其他实例。
func TestLocalHTTP(t *testing.T) {
	if os.Getenv("AGENTBOX_HTTP_TEST") != "1" {
		t.Skip("requires local development dependencies")
	}
	old, oldSecret := cfg, secret
	secret = id()
	cfg.ReplenishInterval = 100 * time.Millisecond
	cfg.Idle = 2 * time.Second
	cfg.Wait = 500 * time.Millisecond
	cfg.Life = 8 * time.Second
	cfg.MinIdle = 1
	initStore()
	var e error
	engine, e = client.New(client.FromEnv)
	if e != nil {
		t.Fatal(e)
	}
	ctx, stop := context.WithCancel(context.Background())
	p.root = ctx
	end := make(chan struct{})
	go func() { p.maintain(); close(end) }()
	defer func() {
		stop()
		<-end
		p.Lock()
		for _, b := range p.all {
			if b.Status != "Creating" {
				p.destroy(b)
			}
		}
		p.Unlock()
		p.wg.Wait()
		sql, _ := db.DB()
		closeResource(sql)
		closeResource(cache)
		closeResource(engine)
		db = nil
		secret = oldSecret
		cfg = old
	}()
	server := httptest.NewServer(instrument(http.HandlerFunc(api)))
	defer server.Close()
	key := env("ADMIN_KEY")
	call := func(method, path, data string, want int) map[string]any {
		req, err := http.NewRequest(method, server.URL+"/api/v1/"+path, strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		r, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer closeResource(r.Body)
		body, err := io.ReadAll(r.Body)
		if err != nil || r.StatusCode != want {
			t.Fatal(path, r.StatusCode, err)
		}
		if strings.Contains(path, "execute-stream") {
			if !strings.Contains(string(body), "event: completed") {
				t.Fatal("SSE")
			}
			return nil
		}
		var v any
		if json.Unmarshal(body, &v) != nil {
			t.Fatal(path)
		}
		m, _ := v.(map[string]any)
		return m
	}
	admin := key
	a := call("POST", "api-keys", `{"Owner":"it`+id()[:10]+`","Hours":1}`, 200)
	call("GET", "api-keys", "", 200)
	key = a["key"].(string)
	call("GET", "api-keys", "", 403)
	for i := 0; i < 40; i++ {
		p.Lock()
		n := p.counts()["Ready"]
		p.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	v := call("POST", "sessions", "", 200)
	if v["Warm"] != true {
		t.Fatal("warm miss")
	}
	s := "sessions/" + v["ID"].(string)
	call("GET", "sessions", "", 200)
	call("GET", s, "", 200)
	sampleSandboxes(ctx)
	if err := reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	call("GET", s, "", 200)
	call("POST", s+"/executions", "{}", 400)
	x := call("POST", s+"/executions", `{"code":"x=150;print(x)"}`, 200)
	if x["stdout"] != "150\n" {
		t.Fatal("state")
	}
	call("POST", s+"/execute-stream", `{"code":"print(x)"}`, 200)
	call("GET", "executions/"+x["execution_id"].(string), "", 200)
	call("GET", "executions", "", 200)
	call("GET", "usage", "", 200)
	call("GET", "dashboard", "", 200)
	// 在第一段处于运行中时，取消另一条排队任务，再单独取消运行者。
	stream := func() (*http.Response, string) {
		req, err := http.NewRequest("POST", server.URL+"/api/v1/"+s+"/execute-stream", strings.NewReader(`{"code":"import time; time.sleep(4)"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(resp.Body)
		if !lines.Scan() || lines.Text() != "event: queued" || !lines.Scan() {
			t.Fatal("expected queued", resp.StatusCode)
		}
		var f map[string]string
		if json.Unmarshal([]byte(strings.TrimPrefix(lines.Text(), "data: ")), &f) != nil || f["execution_id"] == "" {
			t.Fatal("invalid queued")
		}
		return resp, f["execution_id"]
	}
	first, running := stream()
	for i := 0; i < 100; i++ {
		p.Lock()
		active := p.all[v["ID"].(string)].Status == "Running"
		p.Unlock()
		if active {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	// 真实排队超时与心跳均不能释放正在执行者的独占权。
	timeout := call("POST", s+"/executions", `{"code":"x=0"}`, 200)
	if timeout["status"] != "queue_timeout" {
		t.Fatal(timeout["status"])
	}
	time.Sleep(1700 * time.Millisecond)
	second, waiting := stream()
	for i, response := range []*http.Response{second, first} {
		target := []string{waiting, running}[i]
		call("POST", "executions/"+target+"/cancel", "", 200)
		body, err := io.ReadAll(response.Body)
		closeResource(response.Body)
		if err != nil || strings.Count(string(body), "event: cancelled") != 1 {
			t.Fatal("cancellation", err)
		}
		if i == 1 && !strings.Contains(string(body), "event: heartbeat") {
			t.Fatal("heartbeat missing")
		}
		if i == 0 {
			call("GET", s, "", 200)
		}
	}
	call("GET", s, "", 404)
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	inFlight, _ := stream()
	time.Sleep(120 * time.Millisecond)
	call("DELETE", s, "", 200)
	body, err := io.ReadAll(inFlight.Body)
	closeResource(inFlight.Body)
	if err != nil || !strings.Contains(string(body), "event: cancelled") {
		t.Fatal("delete during execution", err)
	}
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	client, _ := stream()
	time.Sleep(100 * time.Millisecond)
	closeResource(client.Body)
	time.Sleep(300 * time.Millisecond)
	call("GET", s, "", 404)
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	call("DELETE", s, "", 200)
	call("GET", s, "", 404)
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	time.Sleep(2500 * time.Millisecond)
	call("GET", s, "", 404)
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	x = call("POST", s+"/executions", `{"code":"import time;time.sleep(.6)","timeout_ms":100}`, 200)
	if x["status"] != "timeout" {
		t.Fatal(x["status"])
	}
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	x = call("POST", s+"/executions", `{"code":"import os;os._exit(7)"}`, 200)
	if x["status"] == "completed" {
		t.Fatal("runner exit")
	}
	call("GET", s, "", 404)
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	x = call("POST", s+"/executions", `{"code":"print('z'*1050000)"}`, 200)
	if x["status"] != "output_limit" || x["truncated"] != true {
		t.Fatal("output")
	}
	v = call("POST", "sessions", "", 200)
	s = "sessions/" + v["ID"].(string)
	p.Lock()
	b := p.all[v["ID"].(string)]
	b.Expires = time.Now().Add(400 * time.Millisecond)
	p.Unlock()
	x = call("POST", s+"/executions", `{"code":"import time;time.sleep(2)"}`, 200)
	if x["status"] == "completed" {
		t.Fatal("life exceeded")
	}
	call("GET", s, "", 404)
	call("GET", "executions/missing", "", 404)
	call("POST", "executions/missing/cancel", "", 404)
	call("GET", "bad/path", "", 404)
	call("GET", "bad", "", 404)
	key = admin
	call("POST", "api-keys", `{"Owner":"!invalid"}`, 400)
	call("DELETE", "api-keys/bootstrap", "", 403)
	call("DELETE", "api-keys/"+a["id"].(string), "", 200)
	key = a["key"].(string)
	call("GET", "sessions", "", 401)
}
