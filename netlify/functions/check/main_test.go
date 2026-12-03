package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"pqtls/internal/probe"
)

func call(t *testing.T, params map[string]string) *events.APIGatewayProxyResponse {
	t.Helper()
	res, err := handler(context.Background(), events.APIGatewayProxyRequest{HTTPMethod: "GET", QueryStringParameters: params})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestHandler(t *testing.T) {
	calls := 0
	check = func(_ context.Context, host string) *probe.Result {
		calls++
		if host == "internal.example" {
			return &probe.Result{Host: host, Verdict: probe.Unreachable, Failure: &probe.Failure{Reason: probe.ReasonBlocked}}
		}
		return &probe.Result{Host: host, Verdict: probe.PQReady}
	}

	for _, q := range []string{"", "127.0.0.1", "example.com:8443", "localhost"} {
		if r := call(t, map[string]string{"host": q}); r.StatusCode != http.StatusBadRequest {
			t.Errorf("host=%q: %d, want 400", q, r.StatusCode)
		}
	}

	r := call(t, map[string]string{"host": "Example.COM"})
	if r.StatusCode != http.StatusMovedPermanently || r.Headers["Location"] != "/api/check?host=example.com" {
		t.Errorf("non-canonical host: %d %v", r.StatusCode, r.Headers)
	}
	r = call(t, map[string]string{"host": "example.com", "bust": "1"})
	if r.StatusCode != http.StatusMovedPermanently {
		t.Errorf("extra params: %d, want 301", r.StatusCode)
	}

	r = call(t, map[string]string{"host": "internal.example"})
	if r.StatusCode != http.StatusForbidden || r.Headers["Netlify-CDN-Cache-Control"] != "" {
		t.Errorf("blocked: %d %v, want uncached 403", r.StatusCode, r.Headers)
	}

	r = call(t, map[string]string{"host": "example.com"})
	var got probe.Result
	if err := json.Unmarshal([]byte(r.Body), &got); err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 200 || got.Verdict != probe.PQReady || r.Headers["Netlify-CDN-Cache-Control"] == "" {
		t.Errorf("ok: %d %+v %v", r.StatusCode, got, r.Headers)
	}
	if calls != 2 {
		t.Errorf("checker called %d times, want 2 (invalid and redirected requests must not probe)", calls)
	}
}
