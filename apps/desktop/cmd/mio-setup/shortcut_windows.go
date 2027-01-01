//go:build windows && amd64

package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shell links use the Windows Shell's IShellLinkW and IPersistFile. No shell,
// script interpreter, or external installer is required.
var (
	ole32        = windows.NewLazySystemDLL("ole32.dll")
	coInit       = ole32.NewProc("CoInitializeEx")
	coDone       = ole32.NewProc("CoUninitialize")
	coCreate     = ole32.NewProc("CoCreateInstance")
	shellLink    = windows.GUID{Data1: 0x00021401, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iShellLinkW  = windows.GUID{Data1: 0x000214f9, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iPersistFile = windows.GUID{Data1: 0x0000010b, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	errLink      = errors.New("无法处理 Mio 快捷方式")
)

type comObject struct{ vtable *[21]uintptr }

func comError(code uintptr) error {
	if int32(code) < 0 {
		return errLink
	}
	return nil
}

func (o *comObject) call(index int, args ...uintptr) error {
	args = append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	h, _, _ := syscall.SyscallN(o.vtable[index], args...)
	runtime.KeepAlive(o)
	return comError(h)
}

func (o *comObject) stringArg(index int, value string, extra ...uintptr) error {
	v, e := windows.UTF16PtrFromString(value)
	if e != nil {
		return e
	}
	var pin runtime.Pinner
	pin.Pin(v)
	defer pin.Unpin()
	err := o.call(index, append([]uintptr{uintptr(unsafe.Pointer(v))}, extra...)...)
	runtime.KeepAlive(v)
	return err
}

func withLink(fn func(link, file *comObject) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, _, _ := coInit.Call(0, 2)
	if err := comError(r); err != nil {
		return err
	}
	defer coDone.Call()
	var link *comObject
	r, _, _ = coCreate.Call(uintptr(unsafe.Pointer(&shellLink)), 0, 1, uintptr(unsafe.Pointer(&iShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if err := comError(r); err != nil || link == nil {
		return errLink
	}
	defer link.call(2)
	var file *comObject
	var pin runtime.Pinner
	pin.Pin(&file)
	defer pin.Unpin()
	if err := link.call(0, uintptr(unsafe.Pointer(&iPersistFile)), uintptr(unsafe.Pointer(&file))); err != nil || file == nil {
		return errLink
	}
	defer file.call(2)
	return fn(link, file)
}

func writeLink(path, target, dir string) error {
	return withLink(func(link, file *comObject) error {
		// IShellLinkW: SetPath, SetWorkingDirectory, SetIconLocation.
		if err := link.stringArg(20, target); err != nil {
			return err
		}
		if err := link.stringArg(9, dir); err != nil {
			return err
		}
		if err := link.stringArg(17, target, 0); err != nil {
			return err
		}
		if err := link.stringArg(7, "Mio · RoamBlocks.Mio.Windows"); err != nil {
			return err
		}
		return file.stringArg(6, path, 1) // IPersistFile::Save
	})
}

func readLink(path string) (string, error) {
	var target string
	err := withLink(func(link, file *comObject) error {
		if err := file.stringArg(5, path, 0); err != nil {
			return err
		}
		buf := make([]uint16, 32768)
		var pin runtime.Pinner
		pin.Pin(&buf[0])
		defer pin.Unpin()
		if err := link.call(6, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); err != nil {
			return err
		}
		if windows.UTF16ToString(buf) != "Mio · RoamBlocks.Mio.Windows" {
			return errLink
		}
		clear(buf)
		if err := link.call(10, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); err != nil || buf[0] != 0 {
			return errLink
		}
		if err := link.call(3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 4); err != nil {
			return err
		}
		target = windows.UTF16ToString(buf)
		return nil
	})
	return target, err
}
