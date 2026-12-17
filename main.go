package main

import (
	"context"
	"fmt"
	"github.com/moby/moby/client"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serve(ctx)
}
func serve(parent context.Context) {
	must(configure())
	secret = env("INSTANCE_SECRET")
	if len(secret) < 32 {
		panic("weak secret")
	}
	initStore()
	sql, e := db.DB()
	must(e)
	defer closeResource(sql)
	defer closeResource(cache)
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		fmt.Println("schema ready")
		return
	}

	// 独占当前数据库，防止第二个控制面误清理正在运行的实例。
	lease, err := sql.Conn(context.Background())
	must(err)
	defer closeResource(lease)
	var acquired int
	must(lease.QueryRowContext(context.Background(), "SELECT GET_LOCK('agentbox_control',0)").Scan(&acquired))
	if acquired != 1 {
		panic("database already managed by another AgentBox")
	}
	engine, e = client.New(client.FromEnv)
	must(e)
	defer closeResource(engine)
	ctx, stop := context.WithCancel(parent)
	if os.Getenv("AB_PROFILE") == "1" {
		old := runtime.SetMutexProfileFraction(5)
		runtime.SetBlockProfileRate(1000000)
		defer runtime.SetMutexProfileFraction(old)
		defer runtime.SetBlockProfileRate(0)
	}
	defer stop()
	p.root = ctx
	leaseDone := make(chan struct{})
	defer func() { stop(); <-leaseDone }()
	go func() {
		defer close(leaseDone)
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if lease.PingContext(ctx) != nil {
					stop()
					return
				}
			}
		}
	}()
	boot, c := context.WithTimeout(ctx, 45*time.Second)
	defer c()
	_, e = engine.ImageInspect(boot, image)
	must(e)
	must(reconcile(boot))
	must(db.Model(&Session{}).Where("status <> ?", "Destroyed").Update("status", "Lost").Error)
	must(db.Model(&Execution{}).Where("status IN ?", []string{"queued", "running"}).Update("status", "interrupted").Error)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/", api)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { reply(w, true) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		h := health(r.Context())
		for _, v := range h {
			if !v {
				w.WriteHeader(503)
				break
			}
		}
		reply(w, h)
	})
	metrics := promhttp.Handler()
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		p.Lock()
		for k, v := range p.counts() {
			states.WithLabelValues(k).Set(float64(v))
		}
		p.Unlock()
		metrics.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /debug/pprof/", func(w http.ResponseWriter, r *http.Request) {
		if k, ok := auth(w, r); ok && k.Scope == "admin" {
			if r.URL.Path == "/debug/pprof/profile" {
				pprof.Profile(w, r)
			} else {
				pprof.Index(w, r)
			}
		} else if ok {
			fail(w, 403, "FORBIDDEN")
		}
	})
	mux.HandleFunc("GET /openapi.yaml", func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "docs/openapi.yaml") })
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	srv := http.Server{Addr: setting("LISTEN", "127.0.0.1:18080"), Handler: instrument(mux), ReadTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	auditDone := make(chan struct{})
	go func() {
		defer close(auditDone)
		sweep := time.NewTicker(time.Minute)
		defer sweep.Stop()
		usage := time.NewTicker(10 * time.Second)
		defer usage.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-sweep.C:
				scan, finish := context.WithTimeout(ctx, 8*time.Second)
				if err := reconcile(scan); err != nil && ctx.Err() == nil {
					slog.Warn("orphan scan failed")
				}
				finish()
			case <-usage.C:
				sampleSandboxes(ctx)
			}
		}
	}()
	stopped := make(chan struct{})
	go func() { defer close(stopped); p.maintain() }()
	listening := make(chan struct{})
	go func() {
		defer close(listening)
		slog.Info("listening", "addr", srv.Addr)
		if e := srv.ListenAndServe(); e != http.ErrServerClosed {
			slog.Error("listen", "error", e)
			stop()
		}
	}()
	<-ctx.Done()
	cleanup, done := context.WithTimeout(context.Background(), 20*time.Second)
	defer done()
	if e = srv.Shutdown(cleanup); e != nil {
		slog.Warn("shutdown timeout")
	}
	<-auditDone
	<-listening
	<-stopped
	p.Lock()
	for _, b := range p.all {
		if b.Status != "Creating" {
			p.destroy(b)
		}
	}
	p.Unlock()
	drained := make(chan struct{})
	go func() { p.wg.Wait(); close(drained) }()
	select {
	case <-drained:
		slog.Info("shutdown complete")
	case <-cleanup.Done():
		slog.Warn("cleanup timeout")
	}
}

func closeResource(c interface{ Close() error }) {
	if err := c.Close(); err != nil {
		slog.Warn("resource close failed", "reason", err)
	}
}
