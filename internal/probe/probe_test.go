package probe

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"slices"
	"testing"
	"time"
)

func ok(version uint16, curve tls.CurveID) attempt {
	return attempt{ran: true, ok: true, state: tls.ConnectionState{Version: version, CurveID: curve}}
}

func fail(stage, reason string) attempt {
	return attempt{ran: true, stage: stage, reason: reason}
}

func TestDecide(t *testing.T) {
	var none attempt
	tests := []struct {
		name    string
		b, a, c attempt
		want    Verdict
	}{
		{"browser picks hybrid", ok(tls.VersionTLS13, tls.X25519MLKEM768), none, none, PQReady},
		{"pq-only works, browser picks x25519", ok(tls.VersionTLS13, tls.X25519), ok(tls.VersionTLS13, tls.X25519MLKEM768), none, SupportedNotPreferred},
		{"pq-only fails", ok(tls.VersionTLS13, tls.X25519), fail(stageHandshake, ReasonHandshake), none, ClassicalOnly},
		{"pq-only fails, p256", ok(tls.VersionTLS13, tls.CurveP256), fail(stageHandshake, ReasonHandshake), none, ClassicalOnly},
		{"tls 1.2", ok(tls.VersionTLS12, tls.X25519), none, none, NoTLS13},
		{"tls 1.2 rsa kex", ok(tls.VersionTLS12, 0), none, none, NoTLS13},
		{"browser fails, classical works", fail(stageHandshake, ReasonTimeout), none, ok(tls.VersionTLS13, tls.X25519), BreaksOnPQHello},
		{"both fail", fail(stageHandshake, ReasonHandshake), none, fail(stageHandshake, ReasonHandshake), Unreachable},
		{"dns", fail(stageConnect, ReasonDNS), none, none, Unreachable},
		{"refused", fail(stageConnect, ReasonRefused), none, none, Unreachable},
		{"blocked", fail(stageConnect, ReasonBlocked), none, none, Unreachable},
	}
	for _, tt := range tests {
		if got := decide(tt.b, tt.a, tt.c); got != tt.want {
			t.Errorf("%s: decide = %s, want %s", tt.name, got, tt.want)
		}
	}
}

// --- integration tests against local TLS servers ---

const testHost = "probe.test"

func testCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: testHost},
		Issuer:                pkix.Name{CommonName: testHost},
		DNSNames:              []string{testHost},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, pool
}

// serve accepts connections on ln and handles each with fn until the test ends.
func serve(t *testing.T, ln net.Listener, fn func(net.Conn)) {
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go fn(c)
		}
	}()
}

func tlsServer(t *testing.T, cfg *tls.Config) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serve(t, ln, func(c net.Conn) {
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		tls.Server(c, cfg).Handshake()
	})
	return ln.Addr().String()
}

// testProber dials addr regardless of the hostname, bypassing the address
// guard (which would rightly block loopback).
func testProber(addr string, roots *x509.CertPool) *Prober {
	var d net.Dialer
	return &Prober{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return d.DialContext(ctx, network, addr)
		},
		Port:           "443",
		Roots:          roots,
		Timeout:        3 * time.Second,
		AttemptTimeout: 700 * time.Millisecond,
	}
}

// prefixConn replays bytes already read from the connection.
type prefixConn struct {
	net.Conn
	r io.Reader
}

func (p *prefixConn) Read(b []byte) (int, error) { return p.r.Read(b) }

func TestCheckIntegration(t *testing.T) {
	cert, roots := testCert(t)
	base := func() *tls.Config {
		return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	}

	pqCfg := base()
	pqCfg.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768, tls.X25519}

	classicalCfg := base()
	classicalCfg.CurvePreferences = []tls.CurveID{tls.X25519}

	tls12Cfg := base()
	tls12Cfg.MaxVersion = tls.VersionTLS12

	// crypto/tls ignores the order of CurvePreferences, so to emulate a
	// server that supports the hybrid but prefers X25519, drop the hybrid
	// whenever the client also offers X25519.
	preferClassicalCfg := base()
	preferClassicalCfg.GetConfigForClient = func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		c := base()
		if slices.Contains(h.SupportedCurves, tls.X25519) {
			c.CurvePreferences = []tls.CurveID{tls.X25519}
		} else {
			c.CurvePreferences = []tls.CurveID{tls.X25519MLKEM768}
		}
		return c, nil
	}

	// Emulates a middlebox that drops ClientHellos too big for one packet,
	// which is what the ~1.2 KB ML-KEM key share produces.
	breaksAddr := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		cfg := base()
		serve(t, ln, func(c net.Conn) {
			defer c.Close()
			c.SetDeadline(time.Now().Add(5 * time.Second))
			hdr := make([]byte, 5)
			if _, err := io.ReadFull(c, hdr); err != nil {
				return
			}
			if n := int(hdr[3])<<8 | int(hdr[4]); n > 1000 {
				return // drop it
			}
			tls.Server(&prefixConn{c, io.MultiReader(bytes.NewReader(hdr), c)}, cfg).Handshake()
		})
		return ln.Addr().String()
	}()

	silentAddr := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		serve(t, ln, func(c net.Conn) {
			time.Sleep(5 * time.Second) // accept, never answer
			c.Close()
		})
		return ln.Addr().String()
	}()

	refusedAddr := func() string {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		ln.Close()
		return addr
	}()

	tests := []struct {
		name       string
		addr       string
		want       Verdict
		wantGroup  string
		wantReason string
	}{
		{"hybrid server", tlsServer(t, pqCfg), PQReady, "X25519MLKEM768", ""},
		{"supports hybrid, prefers classical", tlsServer(t, preferClassicalCfg), SupportedNotPreferred, "X25519", ""},
		{"classical only", tlsServer(t, classicalCfg), ClassicalOnly, "X25519", ""},
		{"tls 1.2 only", tlsServer(t, tls12Cfg), NoTLS13, "", ""},
		{"drops large client hello", breaksAddr, BreaksOnPQHello, "X25519", ""},
		{"never answers", silentAddr, Unreachable, "", ReasonTimeout},
		{"connection refused", refusedAddr, Unreachable, "", ReasonRefused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := testProber(tt.addr, roots).Check(context.Background(), testHost)
			if res.Verdict != tt.want {
				t.Fatalf("verdict = %s, want %s (failure %+v)", res.Verdict, tt.want, res.Failure)
			}
			if tt.wantGroup != "" && (res.Negotiated == nil || res.Negotiated.Group != tt.wantGroup) {
				t.Errorf("negotiated = %+v, want group %s", res.Negotiated, tt.wantGroup)
			}
			if tt.wantReason != "" && (res.Failure == nil || res.Failure.Reason != tt.wantReason) {
				t.Errorf("failure = %+v, want reason %s", res.Failure, tt.wantReason)
			}
			if res.Verdict != Unreachable {
				if res.Certificate == nil || !res.Certificate.Valid || res.Certificate.KeyType != "ECDSA" {
					t.Errorf("certificate = %+v, want valid ECDSA", res.Certificate)
				}
			}
		})
	}
}

func TestCheckReportsInvalidCertSeparately(t *testing.T) {
	cert, _ := testCert(t)
	cfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	// No roots: the self-signed cert won't verify, but key exchange still gets measured.
	res := testProber(tlsServer(t, cfg), x509.NewCertPool()).Check(context.Background(), testHost)
	if res.Verdict != PQReady {
		t.Fatalf("verdict = %s, want %s", res.Verdict, PQReady)
	}
	if res.Certificate == nil || res.Certificate.Valid || res.Certificate.ValidationError == "" {
		t.Errorf("certificate = %+v, want invalid with an error", res.Certificate)
	}
}

func TestCheckBlocksLoopbackWithRealDialer(t *testing.T) {
	res := New().Check(context.Background(), "localhost")
	if res.Verdict != Unreachable || res.Failure == nil || res.Failure.Reason != ReasonBlocked {
		t.Fatalf("got verdict %s failure %+v, want unreachable/blocked_address", res.Verdict, res.Failure)
	}
}

func TestClassify(t *testing.T) {
	if got := classify(&net.DNSError{Err: "no such host", IsNotFound: true}); got != ReasonDNS {
		t.Errorf("dns error classified as %s", got)
	}
	if got := classify(context.DeadlineExceeded); got != ReasonTimeout {
		t.Errorf("deadline classified as %s", got)
	}
	if got := classify(errors.New("remote error: tls: handshake failure")); got != ReasonHandshake {
		t.Errorf("generic classified as %s", got)
	}
}
