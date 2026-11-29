//go:build darwin

package platform

/*
#cgo CFLAGS: -mmacosx-version-min=13.0
#cgo LDFLAGS: -mmacosx-version-min=13.0 -framework CoreGraphics
#include <CoreGraphics/CGWindow.h>
*/
import "C"

// Screen Recording must be checked/requested from the app process, not from
// the helper binary: TCC associates the prompt with the app bundle identity.
func appScreenGranted() bool { return bool(C.CGPreflightScreenCaptureAccess()) }

func appRequestScreen() { C.CGRequestScreenCaptureAccess() }
