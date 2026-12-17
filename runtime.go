package main

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"io"
	"log/slog"
	"strings"
	"time"
)

const image = "agentbox-runner:local"

var engine *client.Client
var secret string

type Frame struct {
	Version int     `json:"protocol_version"`
	Req     string  `json:"request_id"`
	Exec    string  `json:"execution_id"`
	Session string  `json:"session_id"`
	Kind    string  `json:"event_type"`
	Data    string  `json:"payload"`
	Time    float64 `json:"timestamp"`
}
type runtimeBox struct {
	cid  string
	link client.ContainerAttachResult
	pipe *io.PipeReader
	scan *bufio.Scanner
}

func labels(s, t string) map[string]string {
	h := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(h, "agentbox/local/%s/%s", s, t)
	return map[string]string{"application": "agentbox", "environment": "local", "instance_id": digest(secret)[:20], "sandbox_id": s, "created_at": t, "signature": hex.EncodeToString(h.Sum(nil))}
}
func owned(m map[string]string) bool {
	if len(m["sandbox_id"]) != 32 {
		return false
	}
	for k, v := range labels(m["sandbox_id"], m["created_at"]) {
		if v == "" || m[k] != v {
			return false
		}
	}
	return true
}
func reconcile(ctx context.Context) error {
	l, e := engine.ContainerList(ctx, client.ContainerListOptions{All: true})
	if e != nil {
		return e
	}
	for _, c := range l.Items {
		if owned(c.Labels) {
			// 创建预约先于 Docker 调用。巡检时跳过已登记资源，避免误删在途容器。
			p.Lock()
			_, known := p.all[c.Labels["sandbox_id"]]
			p.Unlock()
			if known {
				continue
			}
			b := runtimeBox{cid: c.ID}
			if e = b.remove(); e != nil {
				return e
			}
		}
	}
	return nil
}
func (b *runtimeBox) remove() error {
	if b.pipe != nil {
		closeResource(b.pipe)
		b.link.Close()
		b.pipe = nil
	}
	if b.cid == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	i, e := engine.ContainerInspect(ctx, b.cid, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if !owned(i.Container.Config.Labels) {
		return errors.New("owner mismatch")
	}
	_, e = engine.ContainerRemove(ctx, b.cid, client.ContainerRemoveOptions{Force: true})
	if errdefs.IsNotFound(e) {
		return nil
	}
	return e
}
func host() *container.HostConfig {
	mem := cfg.MemoryMiB << 20
	p := cfg.Pids
	return &container.HostConfig{ReadonlyRootfs: true, NetworkMode: "none", CapDrop: []string{"ALL"}, SecurityOpt: []string{"no-new-privileges:true"}, LogConfig: container.LogConfig{Type: "none"}, Tmpfs: map[string]string{"/work": fmt.Sprintf("size=%dm,uid=65532,gid=65532,mode=0700,noexec,nosuid,nodev", cfg.WorkMiB)}, Resources: container.Resources{NanoCPUs: cfg.MilliCPU * 1000000, Memory: mem, MemorySwap: mem, PidsLimit: &p}}
}
func (b *runtimeBox) start(ctx context.Context, s string) error {
	r, e := engine.ContainerCreate(ctx, client.ContainerCreateOptions{Name: "agentbox-" + s, Config: &container.Config{Image: image, User: "65532:65532", OpenStdin: true, AttachStdin: true, AttachStdout: true, AttachStderr: true, Labels: labels(s, time.Now().UTC().Format(time.RFC3339Nano))}, HostConfig: host()})
	if e != nil {
		return e
	}
	b.cid = r.ID
	if len(r.Warnings) > 0 {
		return fmt.Errorf("runtime warnings %v", r.Warnings)
	}
	a, e := engine.ContainerAttach(ctx, b.cid, client.ContainerAttachOptions{Stream: true, Stdin: true, Stdout: true, Stderr: true})
	if e != nil {
		return e
	}
	pr, pw := io.Pipe()
	b.pipe = pr
	b.link = a
	b.scan = bufio.NewScanner(pr)
	go func() { _, err := stdcopy.StdCopy(pw, io.Discard, a.Reader); pw.CloseWithError(err) }()
	if _, e = engine.ContainerStart(ctx, b.cid, client.ContainerStartOptions{}); e != nil {
		return e
	}
	stop := context.AfterFunc(ctx, a.Close)
	defer stop()
	var f Frame
	if !b.scan.Scan() || json.Unmarshal(b.scan.Bytes(), &f) != nil || f.Version != 1 || f.Kind != "ready" {
		return errors.New("runner unavailable")
	}
	return ctx.Err()
}
func (b *runtimeBox) health() string {
	ctx, c := context.WithTimeout(context.Background(), 2*time.Second)
	defer c()
	i, e := engine.ContainerInspect(ctx, b.cid, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(e) {
		return "container_missing"
	}
	if e != nil {
		return "unavailable"
	}
	if i.Container.State.OOMKilled {
		return "oom"
	}
	if !i.Container.State.Running {
		return "container_stopped"
	}
	return "ok"
}
func stats(ctx context.Context, cid string) map[string]uint64 {
	r, e := engine.ContainerStats(ctx, cid, client.ContainerStatsOptions{})
	if e != nil {
		return nil
	}
	defer closeResource(r.Body)
	var s container.StatsResponse
	if json.NewDecoder(r.Body).Decode(&s) != nil {
		return nil
	}
	return map[string]uint64{"memory": s.MemoryStats.Usage, "cpu_ns": s.CPUStats.CPUUsage.TotalUsage}
}
func (b *runtimeBox) run(ctx context.Context, q Frame, send func(string, string) bool) string {
	stop := context.AfterFunc(ctx, b.link.Close)
	defer stop()
	if json.NewEncoder(b.link.Conn).Encode(q) != nil {
		return "runner_unavailable"
	}
	return receive(b.scan, q, send, cfg.Output)
}
func receive(scan *bufio.Scanner, q Frame, send func(string, string) bool, left int) string {
	started := false
	var f Frame
	for n := 0; scan.Scan(); n++ {
		f = Frame{} // 清空上帧，防止缺字段的帧继承有效标识
		if json.Unmarshal(scan.Bytes(), &f) != nil || f.Version != 1 || f.Exec != q.Exec || f.Req != q.Req || f.Session != q.Session || f.Time <= 0 {
			return "protocol_error"
		}
		if !started {
			if f.Kind != "started" {
				return "protocol_error"
			}
			started = true
			continue
		}
		switch f.Kind {
		case "completed":
			switch f.Data {
			case "completed", "syntax_error", "runtime_error":
				return f.Data
			}
			return "protocol_error"
		case "stdout", "stderr", "result", "error":
			if n > 32768 || len(f.Data) > left {
				if left > 0 && left < len(f.Data) {
					send(f.Kind, strings.ToValidUTF8(f.Data[:left], ""))
				}
				return "output_limit"
			}
			left -= len(f.Data)
			if !send(f.Kind, f.Data) {
				return "cancelled"
			}
		default:
			return "protocol_error"
		}
	}
	if scan.Err() != nil {
		slog.Warn("runner stream failed")
		return "protocol_error"
	}
	return "runner_exit"
}
