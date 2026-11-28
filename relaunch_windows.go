//go:build windows

package main

import "errors"

func relaunchApp() error { return errors.New("relaunch is macOS-only") }
