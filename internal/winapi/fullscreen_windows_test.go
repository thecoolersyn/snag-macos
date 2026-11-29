//go:build windows

package winapi

import "testing"

func TestFullscreenStyle(t *testing.T) {
	const wsCaption = 0x00C00000
	const wsThickFrame = 0x00040000
	if !fullscreenStyle(wsThickFrame) {
		t.Fatal("borderless window should count as fullscreen")
	}
	if fullscreenStyle(wsCaption | wsThickFrame) {
		t.Fatal("maximized window with a caption must not count as fullscreen")
	}
}
