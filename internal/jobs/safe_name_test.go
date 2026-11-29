package jobs

import "testing"

func TestSafeJobNameUsesConfigReservedNameTable(t *testing.T) {
	for _, name := range []string{"CON", "nul", "COM1", "LPT9", "aux.txt"} {
		got := safeJobName(name)
		if got == name || got == "" {
			t.Fatalf("safeJobName(%q) = %q; reserved name not neutralized", name, got)
		}
	}
	if got := safeJobName(".."); got == ".." || got == "" {
		t.Fatalf("safeJobName(\"..\") = %q", got)
	}
}
