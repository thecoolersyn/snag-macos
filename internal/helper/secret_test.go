//go:build darwin

package helper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetSecretUsesStdinNotArgv(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	stdinFile := filepath.Join(dir, "stdin")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" > " + argsFile + "\ncat > " + stdinFile + "\n"
	bin := filepath.Join(dir, "SnagCapture")
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SNAG_HELPER", bin)

	const secret = "sk-PROBE-SECRET-1234"
	if err := SetSecret(secret); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(args), secret) {
		t.Fatalf("secret appeared in helper argv: %q", args)
	}
	got, err := os.ReadFile(stdinFile)
	if err != nil || string(got) != secret {
		t.Fatalf("secret on stdin = %q, %v; want %q", got, err, secret)
	}
}
