// Package probe checks whether a TLS server supports hybrid post-quantum key
// exchange. It makes up to three handshakes, stops after each handshake, and
// never sends an HTTP request. It has no HTTP-serving code so the server, the
// batch scanner and any future CLI share the same Check function.
package probe

import (
	"context"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"

	"pqtls/internal/netguard"
)

// Verdict is the overall classification of a host.
type Verdict string

const (
	PQReady               Verdict = "pq_ready"
	SupportedNotPreferred Verdict = "supported_not_preferred"
	ClassicalOnly         Verdict = "classical_only"
	NoTLS13               Verdict = "no_tls13"
	BreaksOnPQHello       Verdict = "breaks_on_pq_hello"
	Unreachable           Verdict = "unreachable"
)

// Failure reasons, used for unreachable results and failed probes.
const (
	ReasonDNS        = "dns"
	ReasonTimeout    = "timeout"
	ReasonRefused    = "refused"
	ReasonBlocked    = "blocked_address"
	ReasonHandshake  = "handshake_failed"
	ReasonNetwork    = "network"
	stageConnect     = "connect"
	stageHandshake   = "handshake"
	probeBrowser     = "browser"
	probeClassical   = "classical_fallback"
	defaultPort      = "443"
	defaultTimeout   = 8 * time.Second
	defaultAttempt   = 4 * time.Second
	defaultConnectTO = 4 * time.Second
)

// Result is one check of one host. Its JSON form is the public API.
type Result struct {
	Host        string       `json:"host"`
	CheckedAt   time.Time    `json:"checkedAt"`
	Cached      bool         `json:"cached"`
	Verdict     Verdict      `json:"verdict"`
	Negotiated  *Negotiated  `json:"negotiated,omitempty"`
	PQOnlyProbe *ProbeStatus `json:"pqOnlyProbe,omitempty"`
	Fallback    *ProbeStatus `json:"classicalFallbackProbe,omitempty"`
	Certificate *Certificate `json:"certificate,omitempty"`
	Failure     *Failure     `json:"failure,omitempty"`
}

// Negotiated describes the handshake the server chose.
type Negotiated struct {
	Probe       string `json:"probe"` // "browser", or "classical_fallback" when the browser-like probe failed
	TLSVersion  string `json:"tlsVersion"`
	Group       string `json:"group"`
	GroupID     uint16 `json:"groupId"`
	CipherSuite string `json:"cipherSuite"`
	HandshakeMs int64  `json:"handshakeMs"`
}

// ProbeStatus is the outcome of a secondary probe.
type ProbeStatus struct {
	OK      bool   `json:"ok"`
	Skipped bool   `json:"skipped,omitempty"` // outcome implied by the browser-like probe
	Reason  string `json:"reason,omitempty"`
}

// Certificate describes the leaf certificate. Valid is checked separately
// from the key-exchange probes.
type Certificate struct {
	Valid              bool      `json:"valid"`
	ValidationError    string    `json:"validationError,omitempty"`
	KeyType            string    `json:"keyType"`
	KeyDetail          string    `json:"keyDetail,omitempty"`
	SignatureAlgorithm string    `json:"signatureAlgorithm"`
	Subject            string    `json:"subject,omitempty"`
	Issuer             string    `json:"issuer"`
	NotAfter           time.Time `json:"notAfter"`
}

// Failure explains why the browser-like probe failed.
type Failure struct {
	Stage   string `json:"stage"` // "connect" or "handshake"
	Reason  string `json:"reason"`
	Message string `json:"message"`
}

// Prober runs checks. The zero value is not usable; call New.
type Prober struct {
	// DialContext opens the TCP connection. New uses a netguard dialer that
	// refuses internal addresses; tests inject one that allows loopback.
	DialContext func(ctx context.Context, network, addr string) (net.Conn, error)
	// Port is fixed by the operator; users can't choose it.
	Port string
	// Roots for certificate verification; nil means the system pool.
	Roots *x509.CertPool
	// Timeout bounds the whole check; AttemptTimeout bounds each handshake.
	Timeout        time.Duration
	AttemptTimeout time.Duration
	Now            func() time.Time
}

// New returns a Prober with production settings: port 443, SSRF-guarded
// dialer, 4 s connect timeout and 8 s overall timeout.
func New() *Prober {
	return &Prober{
		DialContext:    netguard.NewDialer(defaultConnectTO).DialContext,
		Port:           defaultPort,
		Timeout:        defaultTimeout,
		AttemptTimeout: defaultAttempt,
		Now:            time.Now,
	}
}

// Probe configurations. The order of CurvePreferences doesn't matter to
// crypto/tls (it uses its own preference order); the list controls which
// groups are offered.
var (
	browserCurves   = []tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256}
	pqOnlyCurves    = []tls.CurveID{tls.X25519MLKEM768}
	classicalCurves = []tls.CurveID{tls.X25519, tls.CurveP256}
)

// attempt is the raw outcome of one handshake.
type attempt struct {
	ran      bool
	ok       bool
	stage    string
	reason   string
	err      error
	state    tls.ConnectionState
	duration time.Duration
}

// Check runs the probes against host, which must already be validated with
// netguard.ValidateHost. An unreachable site is a normal result, not an error.
func (p *Prober) Check(ctx context.Context, host string) *Result {
	if p.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.Timeout)
		defer cancel()
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	res := &Result{Host: host, CheckedAt: now().UTC().Truncate(time.Second)}

	// B: browser-like. Records what the server actually picks.
	b := p.handshake(ctx, host, tls.VersionTLS12, browserCurves)

	// A: PQ-only. Proves support even when the server prefers classical.
	var a attempt
	if b.ok && b.state.Version == tls.VersionTLS13 && b.state.CurveID != tls.X25519MLKEM768 {
		a = p.handshake(ctx, host, tls.VersionTLS13, pqOnlyCurves)
	}

	// C: classical fallback, only when B got a connection but no handshake.
	// If C works, the server or a middlebox likely chokes on the larger
	// ClientHello that the ML-KEM key share creates.
	var c attempt
	if !b.ok && b.stage == stageHandshake {
		c = p.handshake(ctx, host, tls.VersionTLS13, classicalCurves)
	}

	res.Verdict = decide(b, a, c)

	switch {
	case b.ok:
		res.Negotiated = negotiated(probeBrowser, b)
		res.Certificate = p.certificate(host, b.state, now())
		switch {
		case a.ran:
			res.PQOnlyProbe = &ProbeStatus{OK: a.ok, Reason: a.reason}
		case b.state.CurveID == tls.X25519MLKEM768:
			res.PQOnlyProbe = &ProbeStatus{OK: true, Skipped: true}
		default:
			res.PQOnlyProbe = &ProbeStatus{OK: false, Skipped: true}
		}
	default:
		res.Failure = &Failure{Stage: b.stage, Reason: b.reason, Message: message(b.reason)}
		if c.ran {
			res.Fallback = &ProbeStatus{OK: c.ok, Reason: c.reason}
		}
		if c.ok {
			res.Negotiated = negotiated(probeClassical, c)
			res.Certificate = p.certificate(host, c.state, now())
		}
	}
	return res
}

// decide maps probe outcomes to a verdict. It is a pure function so every
// verdict can be unit-tested without a network.
func decide(b, a, c attempt) Verdict {
	switch {
	case b.ok && b.state.Version < tls.VersionTLS13:
		return NoTLS13
	case b.ok && b.state.CurveID == tls.X25519MLKEM768:
		return PQReady
	case b.ok && a.ok:
		return SupportedNotPreferred
	case b.ok:
		return ClassicalOnly
	case c.ok:
		return BreaksOnPQHello
	default:
		return Unreachable
	}
}

func (p *Prober) handshake(ctx context.Context, host string, minVersion uint16, curves []tls.CurveID) attempt {
	at := attempt{ran: true}
	if p.AttemptTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.AttemptTimeout)
		defer cancel()
	}

	conn, err := p.DialContext(ctx, "tcp", net.JoinHostPort(host, p.Port))
	if err != nil {
		at.stage, at.err, at.reason = stageConnect, err, classify(err)
		return at
	}
	defer conn.Close()

	cfg := &tls.Config{
		ServerName:       host,
		MinVersion:       minVersion,
		MaxVersion:       tls.VersionTLS13,
		CurvePreferences: curves,
		NextProtos:       []string{"h2", "http/1.1"},
		// InsecureSkipVerify is deliberate: this tool measures key exchange,
		// and a site with an expired or mismatched certificate should still
		// get a key-exchange result. The chain is verified separately in
		// certificate() with x509.Certificate.Verify and reported as its own
		// field. No application data is ever sent over this connection.
		InsecureSkipVerify: true, //nolint:gosec // see comment above
	}
	tc := tls.Client(conn, cfg)
	start := time.Now()
	err = tc.HandshakeContext(ctx)
	at.duration = time.Since(start)
	if err != nil {
		at.stage, at.err, at.reason = stageHandshake, err, classify(err)
		return at
	}
	at.ok = true
	at.state = tc.ConnectionState()
	return at
}

func negotiated(probe string, at attempt) *Negotiated {
	n := &Negotiated{
		Probe:       probe,
		TLSVersion:  tls.VersionName(at.state.Version),
		GroupID:     uint16(at.state.CurveID),
		CipherSuite: tls.CipherSuiteName(at.state.CipherSuite),
		HandshakeMs: at.duration.Milliseconds(),
	}
	if at.state.CurveID != 0 {
		n.Group = at.state.CurveID.String()
	}
	return n
}

func (p *Prober) certificate(host string, cs tls.ConnectionState, now time.Time) *Certificate {
	if len(cs.PeerCertificates) == 0 {
		return nil
	}
	leaf := cs.PeerCertificates[0]
	c := &Certificate{
		KeyType:            leaf.PublicKeyAlgorithm.String(),
		SignatureAlgorithm: leaf.SignatureAlgorithm.String(),
		Subject:            leaf.Subject.CommonName,
		Issuer:             issuerName(leaf),
		NotAfter:           leaf.NotAfter.UTC(),
	}
	if leaf.PublicKeyAlgorithm == x509.UnknownPublicKeyAlgorithm {
		c.KeyType = "unknown"
	}
	switch k := leaf.PublicKey.(type) {
	case *ecdsa.PublicKey:
		c.KeyDetail = k.Curve.Params().Name
	case *rsa.PublicKey:
		c.KeyDetail = fmt.Sprintf("%d-bit", k.N.BitLen())
	}

	inter := x509.NewCertPool()
	for _, ic := range cs.PeerCertificates[1:] {
		inter.AddCert(ic)
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		DNSName:       host,
		Roots:         p.Roots,
		Intermediates: inter,
		CurrentTime:   now,
	})
	c.Valid = err == nil
	if err != nil {
		c.ValidationError = err.Error()
	}
	return c
}

func issuerName(c *x509.Certificate) string {
	if c.Issuer.CommonName != "" {
		return c.Issuer.CommonName
	}
	if len(c.Issuer.Organization) > 0 {
		return c.Issuer.Organization[0]
	}
	return c.Issuer.String()
}

func classify(err error) string {
	var dnsErr *net.DNSError
	var netErr net.Error
	switch {
	case errors.Is(err, netguard.ErrBlocked):
		return ReasonBlocked
	case errors.As(err, &dnsErr):
		if dnsErr.IsTimeout {
			return ReasonTimeout
		}
		return ReasonDNS
	case errors.Is(err, context.DeadlineExceeded),
		errors.As(err, &netErr) && netErr.Timeout():
		return ReasonTimeout
	case errors.Is(err, syscall.ECONNREFUSED):
		return ReasonRefused
	case errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return ReasonHandshake
	}
	var alert tls.AlertError
	var recErr tls.RecordHeaderError
	if errors.As(err, &alert) || errors.As(err, &recErr) {
		return ReasonHandshake
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return ReasonNetwork
	}
	return ReasonHandshake
}

// message is a fixed, user-facing explanation. Raw errors aren't returned
// because they can include resolved addresses.
func message(reason string) string {
	switch reason {
	case ReasonDNS:
		return "The domain name could not be resolved."
	case ReasonTimeout:
		return "The server did not respond in time."
	case ReasonRefused:
		return "The server refused the connection on port 443."
	case ReasonBlocked:
		return "The domain resolves to an address this checker does not connect to."
	case ReasonHandshake:
		return "The TLS handshake failed."
	default:
		return "A network error occurred."
	}
}
