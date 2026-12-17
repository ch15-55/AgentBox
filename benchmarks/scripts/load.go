// 仅对本机 AgentBox 发送有界负载，不接受 URL 参数。
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

var local = "http://127.0.0.1:18080/api/v1/sessions"

var client = http.Client{Transport: &http.Transport{}, Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var mode = flag.String("case", "D", "A–G")
var workers = flag.Int("workers", 1, "1–3")
var count = flag.Int("n", 1, "cycles per worker")
var pause = flag.Duration("pause", 200*time.Millisecond, "interval between cycles")

type sample struct {
	Worker                                       int
	Start                                        int64
	Warm                                         bool
	Create, Execute, First, Queue, Delete, Total float64
	Failure                                      string
	CleanupRetries                               int
	CleanupFailure                               string
}

func elapsed(start time.Time) float64 { return float64(time.Since(start)) / 1e6 }
func call(key, method, path, body string) (io.ReadCloser, error) {
	req, e := http.NewRequest(method, local+path, strings.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	r, e := client.Do(req)
	if e != nil {
		return nil, e
	}
	if r.StatusCode/100 != 2 {
		_ = r.Body.Close()
		return nil, fmt.Errorf("HTTP %d", r.StatusCode)
	}
	return r.Body, nil
}

type session struct {
	ID   string
	Warm bool
}

func open(key string, s *session) error {
	b, e := call(key, "POST", "", "{}")
	if e != nil {
		return e
	}
	defer func() { _ = b.Close() }()
	if json.NewDecoder(b).Decode(s) != nil || len(s.ID) != 32 {
		return errors.New("invalid session")
	}
	return nil
}
func remove(key string, s session) error {
	b, e := call(key, "DELETE", "/"+s.ID, "")
	if e != nil {
		return e
	}
	defer func() { _ = b.Close() }()
	_, e = io.Copy(io.Discard, b)
	return e
}
func execute(key string, s session, m *sample, index int) error {
	t := time.Now()
	code := `{"code":"print(6*7)"}`
	endpoint := "/executions"
	want := "42\n"
	if *mode == "D" {
		code = `{"code":"n=globals().get('n',0)+1; print(n)"}`
		want = fmt.Sprintln(index + 1)
	}
	if *mode == "G" {
		code = `{"code":"import time; print(42); time.sleep(0.1); print(43)"}`
		endpoint = "/execute-stream"
		want = "42\n43\n"
	}
	b, e := call(key, "POST", "/"+s.ID+endpoint, code)
	if e != nil {
		return e
	}
	defer func() { _ = b.Close() }()
	var r struct {
		Status, Stdout string
		Queue          float64 `json:"queue_ms"`
	}
	if *mode != "G" {
		if e = json.NewDecoder(b).Decode(&r); e != nil {
			return e
		}
	} else {
		sc := bufio.NewScanner(b)
		kind := ""
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				kind = line[7:]
			}
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var f struct{ Payload string }
			if e = json.Unmarshal([]byte(line[6:]), &f); e != nil {
				return e
			}
			switch kind {
			case "stdout":
				if m.First == 0 {
					m.First = elapsed(t)
				}
				r.Stdout += f.Payload
			case "completed", "error", "timeout", "cancelled":
				if e = json.Unmarshal([]byte(f.Payload), &r); e != nil {
					return e
				}
			}
		}
		if e = sc.Err(); e != nil {
			return e
		}
	}
	m.Queue = r.Queue
	if r.Status != "completed" {
		return fmt.Errorf("terminal %q", r.Status)
	}
	if r.Stdout != want {
		return errors.New("wrong output")
	}
	return nil
}
func main() {
	flag.Parse()
	if v := os.Getenv("AGENTBOX_BENCH_PORT"); v != "" {
		n, e := strconv.ParseUint(v, 10, 16)
		if e != nil || n < 1024 {
			panic("invalid local port")
		}
		local = fmt.Sprintf("http://127.0.0.1:%d/api/v1/sessions", n)
	}
	run(os.Stdout)
}
func run(w io.Writer) {
	keys := strings.Split(os.Getenv("BENCH_KEYS"), ",")
	if *workers < 1 || *workers > 3 || *count < 1 || *count > 1000 || len(*mode) != 1 || !strings.Contains("ABCDEFG", *mode) || len(keys) < *workers || *pause < 100*time.Millisecond {
		panic("invalid benchmark settings")
	}
	var wg sync.WaitGroup
	results := make(chan sample, *workers)
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key := keys[i]
			var s session
			for j := 0; j < *count; j++ {
				if j > 0 {
					time.Sleep(*pause)
				}
				start := time.Now()
				m := sample{Worker: i, Start: start.UnixMilli()}
				var err error
				if *mode != "D" || j == 0 {
					err = open(key, &s)
					m.Create = elapsed(start)
				}
				m.Warm = s.Warm
				if err == nil {
					t := time.Now()
					err = execute(key, s, &m, j)
					m.Execute = elapsed(t)
					m.Total = elapsed(start)
					if *mode != "D" || j == *count-1 || err != nil {
						t = time.Now()
						if e := remove(key, s); e != nil {
							m.Failure = "delete: " + e.Error()
							// 首次失败仍计入业务失败，后续重试仅用于清理本轮资源。
							for attempt := 1; attempt <= 3; attempt++ {
								time.Sleep(time.Duration(attempt) * 300 * time.Millisecond)
								m.CleanupRetries++
								cleanup := remove(key, s)
								if cleanup == nil || cleanup.Error() == "HTTP 404" {
									m.CleanupFailure = ""
									break
								}
								m.CleanupFailure = cleanup.Error()
							}
						}
						m.Delete = elapsed(t)
					}
				}
				if err != nil {
					m.Failure += err.Error()
				}
				results <- m
				if *mode == "D" && m.Failure != "" {
					break
				}
			}
		}()
	}
	go func() { wg.Wait(); close(results) }()
	enc := json.NewEncoder(w)
	for m := range results {
		if err := enc.Encode(m); err != nil {
			panic(err)
		}
	}
}
