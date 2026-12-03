package netguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestValidateHost(t *testing.T) {
	label63 := strings.Repeat("a", 63)
	// 63*3 + 61 + 3 dots = 253 characters.
	name253 := label63 + "." + label63 + "." + label63 + "." + strings.Repeat("b", 61)
	name254 := label63 + "." + label63 + "." + label63 + "." + strings.Repeat("b", 62)

	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"example.com", "example.com", false},
		{"  WWW.Example.COM  ", "www.example.com", false},
		{"example.com.", "example.com", false},
		{"sub-domain.example.co.uk", "sub-domain.example.co.uk", false},
		{"bücher.example", "xn--bcher-kva.example", false},
		{"xn--bcher-kva.example", "xn--bcher-kva.example", false},
		{"例え.jp", "xn--r8jz45g.jp", false},
		{name253, name253, false},

		{"", "", true},
		{"localhost", "", true},
		{"com", "", true},
		{name254, "", true},
		{strings.Repeat("a", 64) + ".com", "", true},
		{"127.0.0.1", "", true},
		{"127.1", "", true},
		{"8.8.8.8", "", true},
		{"::1", "", true},
		{"[::1]", "", true},
		{"example.com:8443", "", true},
		{"host:443", "", true},
		{"user@example.com", "", true},
		{"https://example.com", "", true},
		{"https://example.com/path?q=1", "", true},
		{"example.com/path", "", true},
		{"exa mple.com", "", true},
		{"-bad.example.com", "", true},
		{"bad-.example.com", "", true},
		{"under_score.example.com", "", true},
		{"a..b.com", "", true},
		{"example.com%2f", "", true},
	}
	for _, tt := range tests {
		got, err := ValidateHost(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ValidateHost(%q) = %q, want error", tt.in, got)
			} else if !errors.Is(err, ErrInvalidHost) {
				t.Errorf("ValidateHost(%q) error %v does not match ErrInvalidHost", tt.in, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ValidateHost(%q) unexpected error: %v", tt.in, err)
		} else if got != tt.want {
			t.Errorf("ValidateHost(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsBlocked(t *testing.T) {
	blocked := []string{
		// loopback
		"127.0.0.1", "127.255.255.254", "::1",
		// private
		"10.0.0.1", "172.16.0.1", "172.31.255.255", "192.168.1.1", "fc00::1", "fd12:3456::1",
		// link-local, including cloud metadata
		"169.254.169.254", "169.254.0.1", "fe80::1",
		// multicast
		"224.0.0.1", "239.255.255.250", "ff02::1", "ff05::2",
		// unspecified and "this network"
		"0.0.0.0", "0.1.2.3", "::",
		// CGNAT, benchmarking, reserved, broadcast
		"100.64.0.1", "100.127.255.254", "198.18.0.1", "198.19.255.255",
		"240.0.0.1", "255.255.255.255", "192.0.0.8",
		// IPv4-mapped IPv6: must be unmapped before checking
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254", "::ffff:0.0.0.0",
		// IPv6 forms that embed IPv4
		"64:ff9b::a00:1", "2002:7f00:1::1", "2001:0:4136:e378::1", "::127.0.0.1",
	}
	allowed := []string{
		"1.1.1.1", "8.8.8.8", "104.16.132.229", "100.63.255.255", "100.128.0.0",
		"198.17.255.255", "198.20.0.0", "172.15.255.255", "172.32.0.0",
		"2606:4700::6810:84e5", "2001:4860:4860::8888", "::ffff:1.1.1.1",
	}
	for _, s := range blocked {
		if !IsBlocked(netip.MustParseAddr(s)) {
			t.Errorf("IsBlocked(%s) = false, want true", s)
		}
	}
	for _, s := range allowed {
		if IsBlocked(netip.MustParseAddr(s)) {
			t.Errorf("IsBlocked(%s) = true, want false", s)
		}
	}
	if !IsBlocked(netip.Addr{}) {
		t.Error("IsBlocked(zero Addr) = false, want true")
	}
}

func TestControl(t *testing.T) {
	tests := []struct {
		addr    string
		wantErr bool
	}{
		{"1.1.1.1:443", false},
		{"[2606:4700::1111]:443", false},
		{"1.1.1.1:8443", true},
		{"127.0.0.1:443", true},
		{"[::1]:443", true},
		{"[::ffff:127.0.0.1]:443", true},
		{"169.254.169.254:443", true},
		{"not-an-addr", true},
	}
	for _, tt := range tests {
		err := Control("tcp", tt.addr, nil)
		if tt.wantErr {
			if !errors.Is(err, ErrBlocked) {
				t.Errorf("Control(%s) = %v, want ErrBlocked", tt.addr, err)
			}
		} else if err != nil {
			t.Errorf("Control(%s) = %v, want nil", tt.addr, err)
		}
	}
}

// The dialer must refuse loopback even when something is listening there, and
// the error must still match ErrBlocked after net's wrapping.
func TestDialerBlocksLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	d := NewDialer(time.Second)
	for _, addr := range []string{ln.Addr().String(), "127.0.0.1:443", "localhost:443"} {
		conn, err := d.DialContext(context.Background(), "tcp", addr)
		if err == nil {
			conn.Close()
			t.Fatalf("dial %s succeeded, want blocked", addr)
		}
		if !errors.Is(err, ErrBlocked) {
			t.Errorf("dial %s error = %v, want ErrBlocked", addr, err)
		}
	}
}
