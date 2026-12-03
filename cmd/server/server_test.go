package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"pqtls/internal/probe"
)

type fakeChecker struct {
	calls atomic.Int32
	fn    func(host string) *probe.Result
}

func (f *fakeChecker) Check(_ context.Context, host string) *probe.Result {
	f.calls.Add(1)
	if f.fn != nil {
		return f.fn(host)
	}
	return &probe.Result{Host: host, Verdict: probe.PQReady, CheckedAt: time.Now()}
}

func newTestServer(t *testing.T, fc *fakeChecker, mutate func(*Config)) http.Handler {
	t.Helper()
	cfg := DefaultConfig()
	cfg.ReportPath = filepath.Join(t.TempDir(), "report.json")
	if mutate != nil {
		mutate(&cfg)
	}
	static := fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><title>app</title>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewServer(cfg, fc, static, log).Handler()
}

func get(h http.Handler, target string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.RemoteAddr = "203.0.113.9:5555"
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e apiError
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("decoding error body %q: %v", rec.Body.String(), err)
	}
	return e.Error.Code
}

func TestCheckInvalidHost(t *testing.T) {
	fc := &fakeChecker{}
	h := newTestServer(t, fc, nil)
	for _, q := range []string{"", "127.0.0.1", "example.com:8443", "https%3A%2F%2Fexample.com", "localhost"} {
		rec := get(h, "/api/check?host="+q)
		if rec.Code != http.StatusBadRequest || errCode(t, rec) != "invalid_host" {
			t.Errorf("host=%q: got %d %s, want 400 invalid_host", q, rec.Code, rec.Body)
		}
	}
	if fc.calls.Load() != 0 {
		t.Error("checker called for invalid input")
	}
}

func TestCheckCaches(t *testing.T) {
	fc := &fakeChecker{}
	h := newTestServer(t, fc, nil)

	var r1, r2 probe.Result
	rec := get(h, "/api/check?host=Example.COM")
	json.Unmarshal(rec.Body.Bytes(), &r1)
	rec = get(h, "/api/check?host=example.com")
	json.Unmarshal(rec.Body.Bytes(), &r2)

	if rec.Code != 200 || r1.Cached || !r2.Cached || r2.Host != "example.com" {
		t.Fatalf("got first cached=%v second cached=%v host=%q code=%d", r1.Cached, r2.Cached, r2.Host, rec.Code)
	}
	if fc.calls.Load() != 1 {
		t.Fatalf("checker called %d times, want 1", fc.calls.Load())
	}
}

func TestCheckRateLimit(t *testing.T) {
	fc := &fakeChecker{}
	h := newTestServer(t, fc, func(c *Config) { c.ClientIPHeader = "Fly-Client-IP" })

	for i := 0; i < 5; i++ {
		rec := get(h, "/api/check?host=site"+string(rune('a'+i))+".example", "Fly-Client-IP", "198.51.100.1")
		if rec.Code != 200 {
			t.Fatalf("request %d: %d, want 200", i, rec.Code)
		}
	}
	rec := get(h, "/api/check?host=sitez.example", "Fly-Client-IP", "198.51.100.1")
	if rec.Code != http.StatusTooManyRequests || errCode(t, rec) != "rate_limited" {
		t.Fatalf("6th request: %d %s, want 429 rate_limited", rec.Code, rec.Body)
	}
	// A different client is unaffected, and so is a cached result.
	if rec := get(h, "/api/check?host=sitez.example", "Fly-Client-IP", "198.51.100.2"); rec.Code != 200 {
		t.Errorf("other client: %d, want 200", rec.Code)
	}
	if rec := get(h, "/api/check?host=sitea.example", "Fly-Client-IP", "198.51.100.1"); rec.Code != 200 {
		t.Errorf("cached result while limited: %d, want 200", rec.Code)
	}
	// X-Forwarded-For must not let a client escape its limit.
	if rec := get(h, "/api/check?host=sitey.example", "Fly-Client-IP", "198.51.100.1", "X-Forwarded-For", "1.2.3.4"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("spoofed XFF: %d, want 429", rec.Code)
	}
}

func TestCheckBlocked(t *testing.T) {
	fc := &fakeChecker{fn: func(host string) *probe.Result {
		return &probe.Result{Host: host, Verdict: probe.Unreachable,
			Failure: &probe.Failure{Stage: "connect", Reason: probe.ReasonBlocked}}
	}}
	h := newTestServer(t, fc, nil)
	for i := 0; i < 2; i++ {
		rec := get(h, "/api/check?host=internal.example")
		if rec.Code != http.StatusForbidden || errCode(t, rec) != "blocked_address" {
			t.Fatalf("got %d %s, want 403 blocked_address", rec.Code, rec.Body)
		}
	}
	if fc.calls.Load() != 2 {
		t.Errorf("blocked result was cached (calls=%d)", fc.calls.Load())
	}
}

func TestCheckUnreachableIs200(t *testing.T) {
	fc := &fakeChecker{fn: func(host string) *probe.Result {
		return &probe.Result{Host: host, Verdict: probe.Unreachable,
			Failure: &probe.Failure{Stage: "connect", Reason: probe.ReasonTimeout}}
	}}
	rec := get(newTestServer(t, fc, nil), "/api/check?host=down.example")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"unreachable"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestReport(t *testing.T) {
	var path string
	h := newTestServer(t, &fakeChecker{}, func(c *Config) { path = c.ReportPath })
	if rec := get(h, "/api/report"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing report: %d, want 503", rec.Code)
	}
	os.WriteFile(path, []byte(`{"sites":[]}`), 0o644)
	if rec := get(h, "/api/report"); rec.Code != 200 || rec.Body.String() != `{"sites":[]}` {
		t.Fatalf("report: %d %s", rec.Code, rec.Body)
	}
}

func TestRoutes(t *testing.T) {
	h := newTestServer(t, &fakeChecker{}, nil)
	cases := []struct {
		path, want string
		code       int
	}{
		{"/healthz", "ok", 200},
		{"/", "<title>app</title>", 200},
		{"/check/example.com", "<title>app</title>", 200},
		{"/report", "<title>app</title>", 200},
		{"/assets/app-1.js", "console.log", 200},
		{"/api/nope", "not_found", 404},
	}
	for _, c := range cases {
		rec := get(h, c.path)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %q, want %d containing %q", c.path, rec.Code, rec.Body, c.code, c.want)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/api/check?host=example.com", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/check: %d, want 405", rec.Code)
	}
}
