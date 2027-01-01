//go:build windows && amd64

package main

import (
	"encoding/binary"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shell links use the Windows Shell's IShellLinkW and IPersistFile. No shell,
// script interpreter, or external installer is required.
var (
	ole32              = windows.NewLazySystemDLL("ole32.dll")
	coInit             = ole32.NewProc("CoInitializeEx")
	coDone             = ole32.NewProc("CoUninitialize")
	coCreate           = ole32.NewProc("CoCreateInstance")
	shellLink          = windows.GUID{Data1: 0x00021401, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iShellLinkW        = windows.GUID{Data1: 0x000214f9, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	shCreateMemStream  = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHCreateMemStream")
	iPersistStream     = windows.GUID{Data1: 0x00000109, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iShellLinkDataList = windows.GUID{Data1: 0x45e2b4ae, Data2: 0xb1c3, Data3: 0x11d0, Data4: [8]byte{0xb9, 0x2f, 0x00, 0xa0, 0xc9, 0x03, 0x12, 0xe1}}
	iPersistFile       = windows.GUID{Data1: 0x0000010b, Data3: 0, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	errLink            = errors.New("无法处理 Mio 快捷方式")
)

const (
	mioLinkDescription      = "Mio · RoamBlocks.Mio.Windows"
	shellLinkHeaderSize     = 0x4c
	slgpRawPath             = 0x4
	slHasArguments          = 0x20
	slHasExpandableTarget   = 0x200
	slHasDarwinID           = 0x1000
	slRunAsUser             = 0x2000
	slPreferEnvironmentPath = 0x02000000
)

type comObject struct{ vtable *[21]uintptr }

func comError(code uintptr) error {
	if int32(code) < 0 {
		return errLink
	}
	return nil
}

func (o *comObject) hresult(index int, args ...uintptr) uintptr {
	args = append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)
	h, _, _ := syscall.SyscallN(o.vtable[index], args...)
	runtime.KeepAlive(o)
	return h
}

func (o *comObject) call(index int, args ...uintptr) error {
	return comError(o.hresult(index, args...))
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

func withLink(fn func(link *comObject) error) error {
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
	return fn(link)
}

func (o *comObject) query(iid *windows.GUID) (*comObject, error) {
	var result *comObject
	var pin runtime.Pinner
	pin.Pin(&result)
	defer pin.Unpin()
	if err := o.call(0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&result))); err != nil || result == nil {
		return nil, errLink
	}
	runtime.KeepAlive(iid)
	return result, nil
}

func writeLink(path, target, dir string) error {
	return withLink(func(link *comObject) error {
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
		if err := link.stringArg(7, mioLinkDescription); err != nil {
			return err
		}
		file, err := link.query(&iPersistFile)
		if err != nil {
			return err
		}
		defer file.call(2)
		return file.stringArg(6, path, 1) // IPersistFile::Save
	})
}

// Read from the same open file handle that may be unlinked. Loading a
// pathname separately would permit replacing the link between check and delete.
func readLink(in io.Reader) (string, error) {
	const maxLink = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(in, maxLink+1))
	if err != nil || len(raw) < shellLinkHeaderSize || len(raw) > maxLink || binary.LittleEndian.Uint32(raw) != shellLinkHeaderSize {
		return "", errLink
	}
	flags := binary.LittleEndian.Uint32(raw[20:])
	if flags&(slHasArguments|slHasDarwinID|slRunAsUser) != 0 {
		return "", errLink
	}
	var target string
	err = withLink(func(link *comObject) error {
		// SHCreateMemStream copies the supplied bytes into the stream.
		p, _, _ := shCreateMemStream.Call(uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)))
		runtime.KeepAlive(raw)
		if p == 0 {
			return errLink
		}
		stream := *(**comObject)(unsafe.Pointer(&p))
		defer stream.call(2)
		persist, err := link.query(&iPersistStream)
		if err != nil {
			return err
		}
		defer persist.call(2)
		if persist.hresult(5, p) != 0 {
			return errLink
		} // IPersistStream::Load
		list, err := link.query(&iShellLinkDataList)
		if err != nil {
			return err
		}
		defer list.call(2)
		var loadedFlags uint32
		var pinFlags runtime.Pinner
		pinFlags.Pin(&loadedFlags)
		defer pinFlags.Unpin()
		if list.hresult(6, uintptr(unsafe.Pointer(&loadedFlags))) != 0 || loadedFlags&(slHasArguments|slHasDarwinID|slRunAsUser) != 0 {
			return errLink
		}
		buf := make([]uint16, 32768)
		var pin runtime.Pinner
		pin.Pin(&buf[0])
		defer pin.Unpin()
		ptr := uintptr(unsafe.Pointer(&buf[0]))
		if link.hresult(6, ptr, uintptr(len(buf))) != 0 || windows.UTF16ToString(buf) != mioLinkDescription {
			return errLink
		}
		clear(buf)
		if link.hresult(10, ptr, uintptr(len(buf))) != 0 || buf[0] != 0 {
			return errLink
		}
		// No Resolve: it could follow moved targets, search, or activate an MSI link.
		clear(buf)
		if link.hresult(3, ptr, uintptr(len(buf)), 0, slgpRawPath) != 0 || buf[0] == 0 || buf[len(buf)-1] != 0 {
			return errLink
		}
		target = windows.UTF16ToString(buf)
		if (flags|loadedFlags)&(slHasExpandableTarget|slPreferEnvironmentPath) != 0 {
			n, err := windows.ExpandEnvironmentStrings(&buf[0], nil, 0)
			if err != nil || n < 2 || n > uint32(len(buf)) {
				return errLink
			}
			expanded := make([]uint16, n)
			if n2, e := windows.ExpandEnvironmentStrings(&buf[0], &expanded[0], n); e != nil || n2 != n {
				return errLink
			}
			target = windows.UTF16ToString(expanded)
			if strings.ContainsRune(target, '%') {
				return errLink
			}
		}
		return nil
	})
	return target, err
}

// targetPath admits only absolute drive paths. Reject device paths, streams,
// UNC targets and ambiguous Win32 components before opening anything.
func targetPath(path string) (string, bool) {
	path = strings.ReplaceAll(path, "/", `\`)
	path = strings.TrimPrefix(path, `\\?\`)
	if len(path) < 4 || path[1] != ':' || path[2] != '\\' || !filepath.IsAbs(path) || strings.ContainsAny(path[3:], `:<>"|?*`) {
		return "", false
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if part == "" || strings.TrimRight(part, " .") != part {
			return "", false
		}
		for _, c := range part {
			if c < 32 {
				return "", false
			}
		}
	}
	return path, true
}

type fileIdentity struct {
	Volume uint64
	ID     [16]byte
}

func openLocalShellFile(path string, access, sharing uint32) (windows.Handle, error) {
	path, ok := targetPath(path)
	if !ok || !localShellDir(filepath.Dir(path)) {
		return 0, errLink
	}
	name, err := windows.UTF16PtrFromString(`\\?\` + path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(name, access, sharing, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	ftype, typeErr := windows.GetFileType(h)
	if typeErr != nil || ftype != windows.FILE_TYPE_DISK || windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = windows.CloseHandle(h)
		return 0, errLink
	}
	return h, nil
}

func launcherFileID(h windows.Handle) (fileIdentity, bool) {
	var id fileIdentity
	err := windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&id)), uint32(unsafe.Sizeof(id)))
	return id, err == nil && id.ID != ([16]byte{})
}

func withSameLauncherFile(left, right string, fn func() error) (bool, error) {
	// Keep both object identities stable until the action completes. An
	// unavailable or unidentifiable target is never accepted by spelling.
	a, err := openLocalShellFile(left, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ)
	if err != nil {
		return false, nil
	}
	defer windows.CloseHandle(a)
	b, err := openLocalShellFile(right, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ)
	if err != nil {
		return false, nil
	}
	defer windows.CloseHandle(b)
	one, ok1 := launcherFileID(a)
	two, ok2 := launcherFileID(b)
	if !ok1 || !ok2 || one != two {
		return false, nil
	}
	if fn != nil {
		return true, fn()
	}
	return true, nil
}
