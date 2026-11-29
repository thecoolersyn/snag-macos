package winapi

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoInitialize     = ole32.NewProc("CoInitialize")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

var (
	clsidShellLink  = syscall.GUID{Data1: 0x00021401, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIShellLinkW  = syscall.GUID{Data1: 0x000214F9, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIPersistFile = syscall.GUID{Data1: 0x0000010B, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

const (
	clsctxInprocServer = 1
	// IShellLinkW vtable slots (after IUnknown's 3).
	iShellLinkSetWorkingDirectory = 9
	iShellLinkSetArguments        = 11
	iShellLinkSetIconLocation     = 17
	iShellLinkSetPath             = 20
	// IPersistFile vtable slots.
	iPersistFileSave = 6
)

// comPtr holds an interface pointer. COM pointers must never be converted to
// uintptr and back across a syscall; keep them as unsafe.Pointer at all times.
type comPtr struct{ p unsafe.Pointer }

func (c *comPtr) call(slot uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(c.p)
	fn := *(*uintptr)(unsafe.Add(vtbl, slot*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(c.p)}, args...)...)
	return r
}

func (c *comPtr) release() {
	if c.p != nil {
		c.call(2) // IUnknown::Release
		c.p = nil
	}
}

func failed(hr uintptr) bool { return int32(hr) < 0 }

// createShellLink creates a .lnk via IShellLink/IPersistFile. This replaces the
// old PowerShell -ExecutionPolicy Bypass subprocess entirely.
func createShellLink(lnk, target, workDir, args string) error {
	// COM apartments are per-thread; keep the goroutine on one OS thread.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitialize.Call(0)
	if failed(hr) {
		return errors.New("could not initialize COM for shortcut creation")
	}
	if hr == 0 { // S_FALSE means COM was already initialized on this thread.
		defer procCoUninitialize.Call()
	}

	var raw unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&raw)))
	if failed(hr) || raw == nil {
		return errors.New("could not create ShellLink COM object")
	}
	link := &comPtr{p: raw}
	defer link.release()

	callString := func(slot uintptr, s string, extra uintptr) error {
		p, err := syscall.UTF16PtrFromString(s)
		if err != nil {
			return err
		}
		if hr := link.call(slot, uintptr(unsafe.Pointer(p)), extra); failed(hr) {
			return errors.New("ShellLink property could not be set")
		}
		return nil
	}
	if err := callString(iShellLinkSetPath, target, 0); err != nil {
		return err
	}
	if err := callString(iShellLinkSetWorkingDirectory, workDir, 0); err != nil {
		return err
	}
	if err := callString(iShellLinkSetArguments, args, 0); err != nil {
		return err
	}
	if err := callString(iShellLinkSetIconLocation, target+",0", 0); err != nil {
		return err
	}

	var persistRaw unsafe.Pointer
	if hr := link.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&persistRaw))); failed(hr) || persistRaw == nil {
		return errors.New("ShellLink does not support IPersistFile")
	}
	persist := &comPtr{p: persistRaw}
	defer persist.release()

	lnkPath, err := syscall.UTF16PtrFromString(lnk)
	if err != nil {
		return err
	}
	// IPersistFile::Save(pszFileName, fRemember, fSaveToCurrentDirectory)
	if hr := persist.call(iPersistFileSave, uintptr(unsafe.Pointer(lnkPath)), 1, 0); failed(hr) {
		return errors.New("could not save shortcut")
	}
	return nil
}
