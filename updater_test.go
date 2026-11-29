package main

import (
	"context"
	"net/http"
	"testing"
)

func TestFetchSumBadURL(t *testing.T) {
	if got := fetchSum(context.Background(), &http.Client{}, "://bad", "Snag.exe"); got != "" {
		t.Fatalf("fetchSum with an invalid URL = %q, want empty", got)
	}
}
