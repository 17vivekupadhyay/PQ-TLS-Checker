// Command check is the Netlify Function behind GET /api/check.
//
// It wraps the same probe.Check the Go server uses. Netlify runs Go only in
// Lambda compatibility mode, which Netlify stops accepting on July 1, 2027;
// after that, deploy cmd/server with the Dockerfile instead.
//
// Differences from cmd/server, because functions keep no memory between calls:
//   - The 1-hour cache is Netlify's CDN (Netlify-CDN-Cache-Control below),
//     keyed by the full URL. Non-canonical spellings of a host are redirected
//     to the canonical one so every spelling shares one cache entry.
//   - Per-IP rate limiting is a rule on the /api/check redirect in netlify.toml.
//   - "cached" is always false in the body; the frontend works out the age of
//     a result from checkedAt.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"

	"pqtls/internal/netguard"
	"pqtls/internal/probe"
)

// check is replaced in tests.
var check = func(ctx context.Context, host string) *probe.Result {
	return probe.New().Check(ctx, host)
}

type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func respond(status int, body any, headers map[string]string) *events.APIGatewayProxyResponse {
	b, _ := json.MarshalIndent(body, "", "  ")
	h := map[string]string{
		"Content-Type":  "application/json; charset=utf-8",
		"Cache-Control": "no-store", // browsers always ask; the CDN does the caching
	}
	for k, v := range headers {
		h[k] = v
	}
	return &events.APIGatewayProxyResponse{StatusCode: status, Headers: h, Body: string(b) + "\n"}
}

func fail(status int, code, msg string) *events.APIGatewayProxyResponse {
	var e apiError
	e.Error.Code, e.Error.Message = code, msg
	return respond(status, e, nil)
}

func handler(ctx context.Context, req events.APIGatewayProxyRequest) (*events.APIGatewayProxyResponse, error) {
	if req.HTTPMethod != "" && req.HTTPMethod != http.MethodGet {
		return fail(http.StatusMethodNotAllowed, "method_not_allowed", "Use GET."), nil
	}
	raw := req.QueryStringParameters["host"]
	host, err := netguard.ValidateHost(raw)
	if err != nil {
		var he *netguard.HostError
		msg := "Enter a domain name, not a URL or IP address."
		if errors.As(err, &he) {
			msg = he.Msg
		}
		return fail(http.StatusBadRequest, "invalid_host", msg), nil
	}
	if raw != host || len(req.QueryStringParameters) > 1 {
		// One URL per host, so the CDN cache can't be bypassed by spelling
		// the host differently or adding junk parameters.
		return &events.APIGatewayProxyResponse{
			StatusCode: http.StatusMovedPermanently,
			Headers:    map[string]string{"Location": "/api/check?host=" + url.QueryEscape(host)},
		}, nil
	}

	res := check(ctx, host)
	if res.Failure != nil && res.Failure.Reason == probe.ReasonBlocked {
		return fail(http.StatusForbidden, "blocked_address", "That domain resolves to an address this checker does not connect to."), nil
	}
	log.Printf("check host=%s verdict=%s", host, res.Verdict)
	return respond(http.StatusOK, res, map[string]string{
		// Cache each host's result at Netlify's CDN for an hour. "durable"
		// shares the entry across edge locations.
		"Netlify-CDN-Cache-Control": "public, durable, max-age=3600",
		"Netlify-Vary":              "query=host",
	}), nil
}

func main() {
	lambda.Start(handler)
}
