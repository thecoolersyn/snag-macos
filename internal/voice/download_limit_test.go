package voice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"snag/internal/progress"
)

func TestFetchRejectsOversizedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 64)))
	}))
	defer srv.Close()
	dst := filepath.Join(t.TempDir(), "part")
	_, err := fetch(context.Background(), srv.Client(), srv.URL, dst, &progress.Writer{}, 8)
	if err == nil {
		t.Fatal("fetch accepted a body larger than the pinned size")
	}
}
