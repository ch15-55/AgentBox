package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestLifecycle(t *testing.T) {
	old := client.Transport
	defer func() { client.Transport = old }()
	key := "test-key"
	t.Setenv("BENCH_KEYS", key)
	for _, tc := range []string{"A", "D", "G", "failure", "bad-result", "throttle"} {
		t.Run(tc, func(t *testing.T) {
			*mode = tc[:1]
			if tc == "failure" || tc == "bad-result" || tc == "throttle" {
				*mode = "B"
			}
			*count = 1
			if tc == "D" {
				*count = 2
			}
			*pause = 100 * time.Millisecond
			opened, removed, ran := 0, 0, 0
			client.Transport = transport(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Authorization") != "Bearer "+key || r.URL.Hostname() != "127.0.0.1" {
					t.Error("scope")
				}
				var body string
				n := 200
				switch {
				case r.Method == "DELETE":
					removed++
					if tc == "throttle" && removed == 1 {
						n = 429
					}
				case strings.HasSuffix(r.URL.Path, "sessions"):
					opened++
					body = `{"ID":"12345678901234567890123456789012"}`
					if tc == "failure" {
						n = 503
					}
				default:
					ran++
					body = `{"status":"completed","stdout":"42\n"}`
					if tc == "bad-result" {
						body = `{"status":"completed","stdout":"wrong"}`
					}
					if tc == "D" {
						if ran == 1 {
							body = `{"status":"completed","stdout":"1\n"}`
						} else {
							body = `{"status":"completed","stdout":"2\n"}`
						}
					}
					if tc == "G" {
						time.Sleep(5 * time.Millisecond)
						body = `event: stdout
data: {"payload":"42\n43\n"}

event: completed
data: {"payload":"{\"status\":\"completed\"}"}

`
					}
				}
				return &http.Response{StatusCode: n, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			var out bytes.Buffer
			run(&out)
			if tc == "throttle" {
				var row sample
				if removed != 2 || json.Unmarshal(out.Bytes(), &row) != nil || row.Failure != "delete: HTTP 429" || row.CleanupRetries != 1 || row.CleanupFailure != "" {
					t.Fatal(removed, row)
				}
				return
			}
			if opened != 1 || tc != "failure" && (removed != 1 || ran != *count) || tc == "failure" && removed != 0 {
				t.Fatal(opened, ran, removed)
			}
			dec := json.NewDecoder(&out)
			for i := 0; i < *count; i++ {
				var row sample
				if dec.Decode(&row) != nil || (row.Failure != "") != (tc == "failure" || tc == "bad-result") || tc == "G" && row.First <= 0 {
					t.Fatal(row)
				}
			}
		})
	}
}
