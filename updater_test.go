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

func TestNewerVersionSemver(t *testing.T) {
	cases := []struct {
		tag, cur string
		want     bool
	}{
		{"v1.2.3", "1.2.2", true},
		{"v1.2.3", "1.2.3", false},
		{"v1.2.3+build.5", "1.2.3+build.1", false},
		{"v1.2.3", "1.2.3-alpha.1", true},
		{"v1.2.3-alpha.10", "v1.2.3-alpha.2", true},
		{"v1.2.3-alpha.2", "v1.2.3-alpha.10", false},
		{"v1.2.3-beta.1", "v1.2.3-alpha.9", true},
		{"v1.2.3-rc.1", "v1.2.3", false},
		{"v1.2.3-alpha", "v1.2.3-alpha.1", false},
		{"v1.2.3-alpha.1.1", "v1.2.3-alpha.1", true},
	}
	for _, tc := range cases {
		if got := newerVersion(tc.tag, tc.cur); got != tc.want {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", tc.tag, tc.cur, got, tc.want)
		}
	}
}
