package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

func event(w http.ResponseWriter, kind, x, data string) bool {
	ctl := http.NewResponseController(w)
	if ctl.SetWriteDeadline(time.Now().Add(3*time.Second)) != nil {
		return false
	}
	defer func() {
		if err := ctl.SetWriteDeadline(time.Time{}); err != nil {
			slog.Debug("deadline reset failed")
		}
	}()
	v, _ := json.Marshal(map[string]string{"execution_id": x, "payload": data})
	_, e := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, v)
	return e == nil && ctl.Flush() == nil
}
func execute(w http.ResponseWriter, r *http.Request, b *box, stream bool) {
	var in struct {
		Code string
		MS   int `json:"timeout_ms"`
	}
	if !decode(w, r, &in) || len(in.Code) > cfg.Code || in.Code == "" || in.MS < 0 || int64(in.MS) > cfg.Timeout.Milliseconds() {
		fail(w, 400, "INVALID_ARGUMENT")
		return
	}
	limit := cfg.Timeout
	if in.MS > 0 {
		limit = time.Duration(in.MS) * time.Millisecond
	}
	x := Execution{ID: id(), SessionID: b.ID, Owner: b.Owner, Status: "queued"}
	ctx, release, ok := p.enqueue(r.Context(), b, x.ID)
	if !ok {
		fail(w, 409, "QUEUE_FULL")
		return
	}
	defer release()
	if db.Create(&x).Error != nil {
		fail(w, 503, "AUDIT_UNAVAILABLE")
		return
	}
	defer func() {
		if x.Status == "cancelled" {
			switch {
			case p.root.Err() != nil:
				x.ErrorType = "shutdown"
			case r.Context().Err() != nil:
				x.ErrorType = "client_disconnect"
			case context.Cause(ctx) == errSessionClosed:
				x.ErrorType = "session_closed"
			case context.Cause(ctx) == errUserCancel:
				x.ErrorType = "cancel_requested"
			default:
				x.ErrorType = "stream_closed"
			}
		}
		finish(&x)
		events.WithLabelValues(x.Status).Inc()
		slog.Info("execution", "module", "executor", "operation", "run", "sandbox_id", b.ID, "error_type", x.ErrorType, "request_id", w.Header().Get("X-Request-ID"), "execution_id", x.ID, "session_id", b.ID, "duration_ms", x.Duration, "status", x.Status)
	}()
	var out, errout, result strings.Builder
	send := func(k, s string) bool {
		if stream {
			return event(w, k, x.ID, s)
		}
		switch k {
		case "stdout":
			out.WriteString(s)
		case "stderr", "error":
			errout.WriteString(s)
		case "result":
			result.WriteString(s)
		}
		return true
	}
	defer func() {
		if !stream {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Second))
		}
		if stream {
			kind := "completed"
			if x.Status == "cancelled" || x.Status == "timeout" {
				kind = x.Status
			} else if x.Status != "completed" {
				kind = "error"
			}
			raw, _ := json.Marshal(x)
			event(w, kind, x.ID, string(raw))
		} else {
			reply(w, struct {
				Execution
				Out    string `json:"stdout"`
				Err    string `json:"stderr"`
				Result string `json:"result"`
			}{x, out.String(), errout.String(), result.String()})
		}
	}()
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		if !send("queued", "") {
			x.Status = "cancelled"
			return
		}
	}
	wait := time.NewTimer(cfg.Wait)
	defer wait.Stop()
	beat := time.NewTicker(2 * time.Second)
	defer beat.Stop()
	p.Lock()
	turn := b.turns[x.ID]
	p.Unlock()
queue:
	for {
		select {
		case <-ctx.Done():
			x.Status = "cancelled"
			return
		case <-wait.C:
			x.Status = "queue_timeout"
			return
		case <-beat.C:
			if !send("heartbeat", "") {
				x.Status = "cancelled"
				return
			}
		case <-turn:
			b.gate <- struct{}{}
			break queue
		}
	}
	defer func() { <-b.gate }()
	p.Lock()
	if ctx.Err() != nil || b.Status != "Bound" || b.life.Err() != nil {
		p.Unlock()
		x.Status = "cancelled"
		return
	}
	b.move("Running")
	b.Runs++
	p.Unlock()
	x.Queue = time.Since(x.CreatedAt).Milliseconds()
	observe("queue", x.CreatedAt)
	startedAt := time.Now().UTC()
	x.StartedAt = &startedAt
	if db.Model(&Execution{}).Where("id = ?", x.ID).Updates(map[string]any{"status": "running", "started_at": startedAt}).Error != nil {
		p.Lock()
		if b.Status == "Running" {
			b.move("Bound")
		}
		p.Unlock()
		x.Status = "audit_unavailable"
		return
	}
	start := time.Now()
	run, c := context.WithTimeout(ctx, limit)
	defer c()
	frames := make(chan [2]string, 8)
	done := make(chan string, 1)
	q := Frame{1, w.Header().Get("X-Request-ID"), x.ID, b.ID, "execute", in.Code, float64(start.Unix())}
	go func() {
		doneStatus := b.run(run, q, func(k, s string) bool {
			select {
			case frames <- [2]string{k, s}:
				return true
			case <-run.Done():
				return false
			}
		})
		close(frames)
		done <- doneStatus
	}()
	if !send("started", "") {
		c()
	}
loop:
	for {
		select {
		case f, open := <-frames:
			if !open {
				break loop
			}
			x.Bytes += len(f[1])
			if f[0] == "error" {
				f[0] = "stderr"
			}
			if !send(f[0], f[1]) {
				c()
				break loop
			}
		case <-beat.C:
			if !send("heartbeat", "") {
				c()
				break loop
			}
		case <-run.Done():
			break loop
		}
	}
	x.Status = <-done
	if run.Err() == context.DeadlineExceeded {
		x.Status = "timeout"
	} else if run.Err() != nil {
		x.Status = "cancelled"
	} else if x.Status == "runner_exit" || x.Status == "protocol_error" {
		if h := b.health(); h != "ok" {
			x.Status = h
		}
	}
	x.Truncated = x.Status == "output_limit"
	x.Duration = time.Since(start).Milliseconds()
	observe("execution", start)
	// 保留成功完成时的容器快照。CPU 是会话累计值，避免误作单次计费。
	if x.Status == "completed" || x.Status == "syntax_error" || x.Status == "runtime_error" {
		snap, stop := context.WithTimeout(ctx, time.Second)
		if v := stats(snap, b.cid); v != nil {
			mem, cpu := v["memory"], v["cpu_ns"]
			x.MemoryBytes = &mem
			x.CPUNS = &cpu
		}
		stop()
	}
	p.Lock()
	b.Active = time.Now().UTC()
	if b.Status == "Running" {
		switch x.Status {
		case "completed", "syntax_error", "runtime_error":
			b.move("Bound")
		default:
			b.move("Broken")
			p.destroy(b)
		}
	}
	s := b.Session
	p.Unlock()
	if e := db.Model(&Session{}).Where("id=? AND status=?", s.ID, "Bound").Updates(map[string]any{"active": s.Active, "runs": s.Runs}).Error; e != nil {
		slog.Warn("session update failed")
	}
}
