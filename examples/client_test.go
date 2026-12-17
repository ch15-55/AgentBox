package examples

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport struct{}

func (testTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	code := 200
	if r.Header.Get("Authorization") != "Bearer example" {
		code = 401
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"status":"completed"}`))}, nil
}
func TestClient(t *testing.T) {
	old := http.DefaultClient
	defer func() { http.DefaultClient = old }()
	http.DefaultClient = &http.Client{Transport: testTransport{}}
	var out map[string]string
	c := Client{Key: "example"}
	if e := c.Do(context.Background(), "POST", "sessions", nil, &out); e != nil || out["status"] != "completed" {
		t.Fatal(e)
	}
	c.Key = "wrong"
	if c.Do(context.Background(), "GET", "sessions", nil, &out) == nil {
		t.Fatal("missing rejection")
	}
	if c.Do(context.Background(), "GET", "sessions", make(chan int), &out) == nil {
		t.Fatal("bad input")
	}
}
