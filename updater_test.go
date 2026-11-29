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

func TestChecksumAssetName(t *testing.T) {
	for _, tc := range []struct {
		name string
		mac  bool
		want bool
	}{
		{"checksums-macos.txt", true, true},
		{"checksums-windows.txt", true, false},
		{"checksums.txt", true, true},
		{"CHECKSUMS-WINDOWS.TXT", false, true},
		{"checksums-macos.txt", false, false},
		{"Snag.exe", false, false},
	} {
		if got := checksumAssetName(tc.name, tc.mac); got != tc.want {
			t.Errorf("checksumAssetName(%q, mac=%v) = %v, want %v", tc.name, tc.mac, got, tc.want)
		}
	}
}
