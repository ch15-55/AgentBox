package main

import (
	"context"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"net/http"
	"strconv"
	"time"
)

var requests = promauto.NewCounterVec(prometheus.CounterOpts{Name: "agentbox_http_total", Help: "HTTP responses by status"}, []string{"status"})

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recorder) WriteHeader(n int)           { w.status = n; w.ResponseWriter.WriteHeader(n) }
func instrument(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &recorder{w, 200}
		h.ServeHTTP(rw, r)
		requests.WithLabelValues(strconv.Itoa(rw.status)).Inc()
	})
}

var sandboxSamples = promauto.NewGaugeVec(prometheus.GaugeOpts{Name: "agentbox_sandbox_sample", Help: "Sum of last sampled live container statistics; cpu_ns resets with container lifetimes"}, []string{"field"})

func sampleSandboxes(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	p.Lock()
	var ids []string
	for _, b := range p.all {
		if b.Status == "Ready" || b.Status == "Running" || b.Status == "Bound" {
			ids = append(ids, b.cid)
		}
	}
	p.Unlock()
	var cpu, mem, observed uint64
	for _, cid := range ids {
		if s := stats(ctx, cid); s != nil {
			cpu += s["cpu_ns"]
			mem += s["memory"]
			observed++
		}
	}
	sandboxSamples.WithLabelValues("cpu_ns").Set(float64(cpu))
	sandboxSamples.WithLabelValues("memory_bytes").Set(float64(mem))
	sandboxSamples.WithLabelValues("observed").Set(float64(observed))
}
