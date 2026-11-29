//go:build darwin

package main

/*
#cgo LDFLAGS: -mmacosx-version-min=13.0
*/
import "C"

// Plain `go build` would otherwise link the app at macOS 11 while the code
// requires 13.0; keep the deployment target consistent with build.sh.
