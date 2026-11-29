package upload

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseSXCURejectsOversizedFile(t *testing.T) {
	big := append([]byte(`{"Version":"1.0",`), bytes.Repeat([]byte("x"), maxSXCUSize)...)
	if _, err := ParseSXCU(big); err == nil {
		t.Fatal("ParseSXCU accepted a file above the size cap")
	}
}

func TestRegexGroupBoundsPattern(t *testing.T) {
	if _, err := regexGroup("body", strings.Repeat("a", maxSXCUPatternLen+1), "1"); err == nil {
		t.Fatal("regexGroup accepted an oversized pattern")
	}
}
