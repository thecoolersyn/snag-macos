package mediaserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestShutdownClosesListener(t *testing.T) {
	s, err := Start(func(string, string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.Base + "/m/clip/id?t=" + s.Token())
	if err != nil {
		t.Fatalf("server not reachable before shutdown: %v", err)
	}
	resp.Body.Close()
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if resp, err := http.Get(s.Base + "/"); err == nil {
		resp.Body.Close()
		t.Fatal("listener still accepts connections after Shutdown")
	}
	// Calling twice must be harmless.
	if err := s.Shutdown(context.Background()); err != nil {
		t.Fatalf("second Shutdown: %v", err)
	}
}

func TestOriginAllowed(t *testing.T) {
	base := "http://127.0.0.1:12345"
	r := httptest.NewRequest(http.MethodGet, base+"/m/clip/id?t=x", nil)
	if !originAllowed(r, base) {
		t.Fatal("same-origin request was rejected")
	}
	r.Header.Set("Origin", "https://evil.example")
	if originAllowed(r, base) {
		t.Fatal("cross-origin request was accepted")
	}
	r.Header.Del("Origin")
	r.Host = "evil.example"
	if originAllowed(r, base) {
		t.Fatal("foreign Host was accepted")
	}
}
