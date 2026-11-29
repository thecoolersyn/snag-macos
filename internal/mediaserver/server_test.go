package mediaserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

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
