package winapi

import (
	"os"
	"testing"
)

func TestSafeAfterExitPathRejectsShellMetacharacters(t *testing.T) {
	for _, p := range []string{
		`C:\Temp\x.bat & calc.exe`,
		`C:\Temp\%TEMP%\x`,
		`C:\Temp\a|b`,
		`C:\Temp\a^b`,
		`C:\Temp\a!b`,
		`C:\Temp\"quoted"`,
		`relative.exe`,
		``,
	} {
		if err := safeAfterExitPath(p); err == nil {
			t.Errorf("safeAfterExitPath(%q) accepted an unsafe path", p)
		}
	}
}

func TestSafeAfterExitPathAllowsPlainAbsolutePath(t *testing.T) {
	if err := safeAfterExitPath(`C:\Program Files\Snag\Snag.exe`); err != nil {
		t.Fatalf("safeAfterExitPath rejected a normal path: %v", err)
	}
}

func TestWriteAfterExitBatUsesTypedAction(t *testing.T) {
	name, err := writeAfterExitBat(AfterExitAction{Kind: AfterExitLaunch, Path: `C:\Program Files\Snag\Snag.exe`})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(name) })
}
