package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	p := filepath.Join(home, "Applications", "Snag.app")
	got := redactPath(p)
	if strings.Contains(got, filepath.Base(home)) || strings.Contains(got, home) {
		t.Fatalf("bundle path leaked the home directory: %q", got)
	}
	if filepath.ToSlash(got) != "~/Applications/Snag.app" {
		t.Fatalf("redacted path = %q", got)
	}
}
