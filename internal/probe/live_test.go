//go:build live

// Live checks against real sites. Run with: go test -tags live ./internal/probe/
package probe

import (
	"context"
	"testing"
)

func TestLiveCloudflare(t *testing.T) {
	// Cloudflare enables hybrid PQ key agreement on every domain it serves.
	res := New().Check(context.Background(), "cloudflare.com")
	if res.Verdict != PQReady {
		t.Fatalf("cloudflare.com verdict = %s, want %s (negotiated %+v, failure %+v)",
			res.Verdict, PQReady, res.Negotiated, res.Failure)
	}
	if res.Certificate == nil || !res.Certificate.Valid {
		t.Errorf("cloudflare.com certificate = %+v, want valid", res.Certificate)
	}
}
