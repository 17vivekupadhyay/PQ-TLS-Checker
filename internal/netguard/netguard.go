// Package netguard keeps the checker from being used for server-side request
// forgery (SSRF). It validates user-supplied hostnames and inspects every IP
// address at dial time, so a name that resolves to an internal address (or
// re-resolves to one later, as in DNS rebinding) is refused.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/idna"
)

// MaxHostLen is the longest hostname accepted, per RFC 1035.
const MaxHostLen = 253

// AllowedPort is the only port the checker will ever connect to.
const AllowedPort = 443

var (
	// ErrInvalidHost is returned by ValidateHost for anything that is not a
	// plain domain name.
	ErrInvalidHost = errors.New("invalid host")
	// ErrBlocked is returned (wrapped) by the dialer when a resolved address
	// is in a blocked range or the port is not AllowedPort.
	ErrBlocked = errors.New("blocked address")
)

// HostError explains why a hostname was rejected. It matches ErrInvalidHost
// with errors.Is.
type HostError struct{ Msg string }

func (e *HostError) Error() string        { return e.Msg }
func (e *HostError) Is(target error) bool { return target == ErrInvalidHost }

func invalid(msg string) error { return &HostError{Msg: msg} }

// ValidateHost checks that input is a bare domain name and returns its
// normalized ASCII (punycode) form. It rejects IP literals, ports, user@
// prefixes, schemes and paths: the frontend strips those from pasted URLs, but
// the backend is the source of truth and accepts only the name itself.
func ValidateHost(input string) (string, error) {
	h := strings.TrimSpace(input)
	if h == "" {
		return "", invalid("Enter a domain name.")
	}
	if strings.ContainsAny(h, "/\\?#@: \t[]%") {
		return "", invalid("Enter a domain name, not a URL or IP address.")
	}
	h = strings.TrimSuffix(h, ".") // fully-qualified form is the same host
	if _, err := netip.ParseAddr(h); err == nil {
		return "", invalid("Enter a domain name, not a URL or IP address.")
	}

	ascii, err := idna.Lookup.ToASCII(h)
	if err != nil {
		return "", invalid("That doesn't look like a valid domain name.")
	}
	ascii = strings.ToLower(ascii)

	if len(ascii) > MaxHostLen {
		return "", invalid("Domain name is too long.")
	}
	labels := strings.Split(ascii, ".")
	if len(labels) < 2 {
		return "", invalid("Enter a full domain name, such as example.com.")
	}
	for _, l := range labels {
		if !validLabel(l) {
			return "", invalid("That doesn't look like a valid domain name.")
		}
	}
	// A numeric final label is never a real TLD; this also catches odd IPv4
	// spellings like "127.1" that ParseAddr doesn't accept.
	if allDigits(labels[len(labels)-1]) {
		return "", invalid("Enter a domain name, not a URL or IP address.")
	}
	return ascii, nil
}

func validLabel(l string) bool {
	if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
		return false
	}
	for i := 0; i < len(l); i++ {
		c := l[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// Extra ranges netip.Addr has no predicate for.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),      // "this network"
	netip.MustParsePrefix("100.64.0.0/10"),  // carrier-grade NAT (also some cloud internals)
	netip.MustParsePrefix("192.0.0.0/24"),   // IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"),  // benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),    // reserved, includes 255.255.255.255
	netip.MustParsePrefix("::/96"),          // deprecated IPv4-compatible IPv6
	netip.MustParsePrefix("64:ff9b::/96"),   // NAT64, can embed internal IPv4
	netip.MustParsePrefix("64:ff9b:1::/48"), // local-use NAT64
	netip.MustParsePrefix("2002::/16"),      // 6to4, embeds IPv4
	netip.MustParsePrefix("2001::/32"),      // Teredo, embeds IPv4
	netip.MustParsePrefix("100::/64"),       // discard-only
}

// IsBlocked reports whether the checker must refuse to connect to a.
func IsBlocked(a netip.Addr) bool {
	if !a.IsValid() {
		return true
	}
	// IPv4-mapped IPv6 (::ffff:127.0.0.1) would slip past the IPv4 checks
	// below without this.
	a = a.Unmap()
	if a.IsLoopback() || a.IsPrivate() || a.IsUnspecified() ||
		a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// Control is a net.Dialer Control function. It runs for every address the
// dialer actually tries, after DNS resolution, so it sees the real IP.
func Control(network, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBlocked, err)
	}
	if ap.Port() != AllowedPort {
		return fmt.Errorf("%w: port %d", ErrBlocked, ap.Port())
	}
	if IsBlocked(ap.Addr()) {
		return fmt.Errorf("%w: %s", ErrBlocked, ap.Addr())
	}
	return nil
}

// NewDialer returns a dialer that refuses blocked addresses and ports.
func NewDialer(connectTimeout time.Duration) *net.Dialer {
	return &net.Dialer{Timeout: connectTimeout, Control: Control}
}
