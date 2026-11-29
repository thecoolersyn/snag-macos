package main

import (
	"os"
	"strings"
	"testing"
)

func TestRedactLogLineRemovesPathsAndSecrets(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no user home directory")
	}
	cases := []struct {
		in   string
		want string
	}{
		{"open " + home + `\Videos\clip.mp4 failed`, "open ~"},
		{`open C:\ProgramData\Snag\settings.json failed`, "open <path> failed"},
		{`sending authorization=Bearer-abc123 to host`, "sending authorization=<redacted> to host"},
		{`api_key=sk-live-12345 saved`, "api_key=<redacted> saved"},
	}
	for _, tc := range cases {
		got := redactLogLine(tc.in)
		if !strings.Contains(got, tc.want) {
			t.Errorf("redactLogLine(%q) = %q, want it to contain %q", tc.in, got, tc.want)
		}
		if strings.Contains(got, home) {
			t.Errorf("redactLogLine(%q) still contains home directory", tc.in)
		}
	}
}
