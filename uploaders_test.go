package main

import (
	"strings"
	"testing"
)

func TestHostOfDropsUserinfo(t *testing.T) {
	got := hostOf("https://user:password@uploads.example:8443/path")
	if got != "uploads.example:8443" {
		t.Fatalf("hostOf = %q, want uploads.example:8443", got)
	}
	if strings.Contains(got, "password") {
		t.Fatal("credentials leaked into the host label")
	}
}
