//go:build windows

package winapi

import (
	"syscall"
	"unsafe"
)

const (
	genericRead             = 0x80000000
	genericWrite            = 0x40000000
	fileShareReadWrite      = 0x00000003
	openExisting            = 3
	fileFlagBackupSemantics = 0x02000000
)

var (
	procCreateFileDirectory = kernel32.NewProc("CreateFileW")
	procFlushDirectory      = kernel32.NewProc("FlushFileBuffers")
	procCloseDirectory      = kernel32.NewProc("CloseHandle")
)

// SyncDirectory flushes a directory entry to disk. Windows cannot call Sync on
// a directory opened by os.Open, but CreateFileW with FILE_FLAG_BACKUP_SEMANTICS
// yields a flushable handle, so atomic settings writes can be made durable.
func SyncDirectory(path string) error {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, _, callErr := procCreateFileDirectory.Call(
		uintptr(unsafe.Pointer(p)),
		genericRead|genericWrite, // FlushFileBuffers requires both on a directory
		fileShareReadWrite,
		0,
		openExisting,
		fileFlagBackupSemantics,
		0,
	)
	if h == 0 || h == uintptr(syscall.InvalidHandle) {
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return syscall.EINVAL
	}
	defer procCloseDirectory.Call(h)
	if ok, _, err := procFlushDirectory.Call(h); ok == 0 {
		if err != nil && err != syscall.Errno(0) {
			return err
		}
		return syscall.EIO
	}
	return nil
}
