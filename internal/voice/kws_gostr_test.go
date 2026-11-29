//go:build windows

package voice

import (
	"strings"
	"testing"
)

func TestGoStrStopsAtNUL(t *testing.T) {
	buf := make([]byte, 300)
	copy(buf, "snag")
	if got := gostr(&buf[0]); got != "snag" {
		t.Fatalf("gostr = %q, want snag", got)
	}
}

func TestGoStrBoundsUnterminatedBuffer(t *testing.T) {
	buf := []byte(strings.Repeat("x", maxKWSKeywordBytes+64))
	if got := gostr(&buf[0]); len(got) != maxKWSKeywordBytes {
		t.Fatalf("gostr length = %d, want %d", len(got), maxKWSKeywordBytes)
	}
}

func TestGoStrNil(t *testing.T) {
	if got := gostr(nil); got != "" {
		t.Fatalf("gostr(nil) = %q", got)
	}
}
