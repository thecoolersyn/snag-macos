//go:build windows

package main

import "testing"

func TestInstallerOwnedFile(t *testing.T) {
	for _, name := range []string{"Uninstall Snag.exe", "Snag.exe.old", "Snag.exe.new", "snag.exe.OLD"} {
		if !installerOwnedFile(name) {
			t.Errorf("%q should be owned by the installer", name)
		}
	}
	for _, name := range []string{"my notes.txt", "library.json", "SnagSetup.exe"} {
		if installerOwnedFile(name) {
			t.Errorf("%q should stop the app-directory removal", name)
		}
	}
}
