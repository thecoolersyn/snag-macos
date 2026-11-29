//go:build darwin

package recorder

import (
	"testing"

	"snag/internal/winapi"
)

func TestDisplayChanged(t *testing.T) {
	base := winapi.Monitor{Label: "Built-in", Width: 1440, Height: 900}
	if displayChanged(base, base) {
		t.Fatal("identical display reported as changed")
	}
	if !displayChanged(base, winapi.Monitor{Label: "External", Width: 1440, Height: 900}) {
		t.Fatal("a different display at the same resolution must trigger a restart")
	}
	if !displayChanged(base, winapi.Monitor{Label: "Built-in", Width: 1920, Height: 1080}) {
		t.Fatal("resolution change must trigger a restart")
	}
}
