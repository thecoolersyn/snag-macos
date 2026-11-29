package upload

import (
	"context"
	"net"
	"strings"
	"testing"
)

func TestValidateRequestURLRejectsUnsafeTargets(t *testing.T) {
	bad := []string{
		"http://example.com/upload",
		"HTTP://127.0.0.1:8080",
		"https://localhost/upload",
		"https://api.localhost/upload",
		"https://service.local/upload",
		"https://127.0.0.1/upload",
		"https://10.0.0.5/upload",
		"https://192.168.1.1/upload",
		"https://169.254.169.254/latest/meta-data",
		"https://[::1]/upload",
		"https://0.0.0.0/upload",
		"https://user:pass@example.com/upload",
		"https:///upload",
		"not a url",
	}
	for _, raw := range bad {
		if err := validateRequestURL(raw); err == nil {
			t.Errorf("validateRequestURL(%q) accepted an unsafe target", raw)
		}
	}
}

func TestValidateRequestURLAllowsPublicHTTPS(t *testing.T) {
	for _, raw := range []string{
		"https://example.com/upload",
		"https://example.com:8443/{filename}",
		"https://Sub.Example.COM/u?k=v",
	} {
		if err := validateRequestURL(raw); err != nil {
			t.Errorf("validateRequestURL(%q) rejected a public URL: %v", raw, err)
		}
	}
}

func TestValidateResolvedURLRejectsPrivateLiteral(t *testing.T) {
	// Expansion happens before validation, so a template that rewrites the
	// host must be caught here as well.
	expanded := strings.Replace("https://example.com/{filename}", "example.com", "127.0.0.1", 1)
	if err := validateResolvedURL(context.Background(), expanded); err == nil {
		t.Fatal("validateResolvedURL accepted an expanded loopback host")
	}
}

func TestSafeDialerRejectsPrivateAddress(t *testing.T) {
	d := safeDialer()
	if d.Control == nil {
		t.Fatal("safe dialer has no connect-time check")
	}
	if err := d.Control("tcp", "127.0.0.1:443", nil); err == nil {
		t.Fatal("dialer accepted 127.0.0.1")
	}
	if err := d.Control("tcp", "[::1]:443", nil); err == nil {
		t.Fatal("dialer accepted ::1")
	}
	if err := d.Control("tcp", "192.168.0.1:443", nil); err == nil {
		t.Fatal("dialer accepted a private address")
	}
	if err := d.Control("tcp", "93.184.216.34:443", nil); err != nil {
		t.Fatalf("dialer rejected a public address: %v", err)
	}
}

func TestForbiddenIP(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.0.1", "169.254.1.1", "0.0.0.0", "::1", "fe80::1", "224.0.0.1"} {
		if !forbiddenIP(net.ParseIP(s)) {
			t.Errorf("forbiddenIP(%q) = false", s)
		}
	}
	for _, s := range []string{"93.184.216.34", "8.8.8.8", "2606:4700::1111"} {
		if forbiddenIP(net.ParseIP(s)) {
			t.Errorf("forbiddenIP(%q) = true", s)
		}
	}
}
