//go:build windows

package library

import "snag/internal/winapi"

// Windows deletes go to the Recycle Bin so a bad prune or an accidental
// delete can be undone (WIN-031).
func recyclePath(path string) error { return winapi.Recycle(path) }

func recyclePaths(paths ...string) error { return winapi.Recycle(paths...) }
