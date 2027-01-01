package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Use the same shell COM interfaces and filesystem display name as MyGo's folder dialog.
func pickRoot() int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2) // COINIT_APARTMENTTHREADED
	if int32(hr) < 0 {
		return 1
	}
	defer ole.NewProc("CoUninitialize").Call()

	clsid := syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iid := syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	var dialog *[32]uintptr
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&dialog)))
	if int32(hr) < 0 || dialog == nil {
		return 1
	}
	table := *(**[32]uintptr)(unsafe.Pointer(dialog))
	this := uintptr(unsafe.Pointer(dialog))
	defer syscall.SyscallN(table[2], this) // IUnknown.Release

	var opts uint32
	hr, _, _ = syscall.SyscallN(table[10], this, uintptr(unsafe.Pointer(&opts))) // IFileDialog.GetOptions
	if int32(hr) < 0 {
		return 1
	}
	const pickFolders = 0x20 | 0x40 | 0x800 | 0x00100000 | 0x02000000 // Include NODEREFERENCELINKS and DONTADDTORECENT.
	hr, _, _ = syscall.SyscallN(table[9], this, uintptr(opts|pickFolders))
	if int32(hr) < 0 {
		return 1
	}
	title, _ := syscall.UTF16PtrFromString("为 Mio 项目选择目录")
	hr, _, _ = syscall.SyscallN(table[17], this, uintptr(unsafe.Pointer(title))) // SetTitle
	if int32(hr) < 0 {
		return 1
	}
	hr, _, _ = syscall.SyscallN(table[3], this, 0) // IModalWindow.Show
	if uint32(hr) == 0x800704c7 {                  // HRESULT_FROM_WIN32(ERROR_CANCELLED)
		if json.NewEncoder(os.Stdout).Encode(nil) != nil {
			return 1
		}
		return 0
	}
	if int32(hr) < 0 {
		return 1
	}
	var item *[16]uintptr
	hr, _, _ = syscall.SyscallN(table[20], this, uintptr(unsafe.Pointer(&item))) // GetResult
	if int32(hr) < 0 || item == nil {
		return 1
	}
	shell := *(**[16]uintptr)(unsafe.Pointer(item))
	defer syscall.SyscallN(shell[2], uintptr(unsafe.Pointer(item)))
	var name *uint16
	hr, _, _ = syscall.SyscallN(shell[5], uintptr(unsafe.Pointer(item)), 0x80058000, uintptr(unsafe.Pointer(&name))) // GetDisplayName(SIGDN_FILESYSPATH)
	if int32(hr) < 0 || name == nil {
		return 1
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(name)))
	for i := 0; i <= 2048; i++ {
		if *(*uint16)(unsafe.Add(unsafe.Pointer(name), 2*i)) == 0 {
			path := syscall.UTF16ToString(unsafe.Slice(name, i))
			// DRIVE_FIXED only. Reject network mappings and removable drives before binding.
			volume := filepath.VolumeName(path)
			if len(volume) != 2 || volume[1] != ':' {
				return 2
			}
			base, _ := syscall.UTF16PtrFromString(volume + "\\")
			kind, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(base)))
			if kind != 3 {
				return 2
			}
			if json.NewEncoder(os.Stdout).Encode(path) == nil {
				return 0
			}
			break
		}
	}
	return 1
}
