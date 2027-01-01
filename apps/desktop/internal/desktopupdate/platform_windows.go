//go:build windows && amd64

package desktopupdate

import (
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func localPath(p string) bool {
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return false
	}
	vol := filepath.VolumeName(p)
	if len(vol) != 2 || vol[1] != ':' || strings.ContainsAny(p[2:], ":\x00") {
		return false
	}
	root, e := windows.UTF16PtrFromString(vol + `\`)
	return e == nil && windows.GetDriveType(root) == windows.DRIVE_FIXED
}

func reparse(p string) (bool, error) {
	ptr, e := windows.UTF16PtrFromString(`\\?\` + p)
	if e != nil {
		return false, e
	}
	attrs, e := windows.GetFileAttributes(ptr)
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0, e
}

func tryLock(p string) (func(), error) {
	if err := checkPath(filepath.Dir(p), true); err != nil {
		return nil, err
	}
	if err := checkPath(p, false); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(p, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	var o windows.Overlapped
	if err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &o); err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, ErrBusy
		}
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() { _ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &o); _ = f.Close() })
	}, nil
}

// A status reader must not block the atomic state replacement on Windows.
func openSharedRead(p string) (*os.File, error) {
	ptr, err := windows.UTF16PtrFromString(`\\?\` + p)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	info := windows.ByHandleFileInformation{}
	if err = windows.GetFileInformationByHandle(h, &info); err != nil || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 {
		_ = windows.CloseHandle(h)
		return nil, ErrInstall
	}
	return os.NewFile(uintptr(h), p), nil
}

func replaceFile(from, to string) error {
	// The first write has no reader to preserve. Use the standard rename path
	// for immutable receipts and initial installation state.
	if _, err := os.Lstat(to); errors.Is(err, os.ErrNotExist) {
		return os.Rename(from, to)
	} else if err != nil {
		return err
	}
	src, err := windows.UTF16PtrFromString(`\\?\` + from)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(src, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	// FILE_RENAME_INFO (amd64): flags at 0, root HANDLE at 8, byte length
	// at 16, inline UTF-16 name at 20. POSIX replacement lets old read
	// handles finish reading the old state while new readers see the new one.
	name, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	buf := make([]byte, max(24, 20+2*len(name)))
	binary.LittleEndian.PutUint32(buf, 3) // REPLACE_IF_EXISTS | POSIX_SEMANTICS
	binary.LittleEndian.PutUint32(buf[16:], uint32(2*(len(name)-1)))
	for i, r := range name {
		binary.LittleEndian.PutUint16(buf[20+2*i:], r)
	}
	for attempt := 0; ; attempt++ {
		err = windows.SetFileInformationByHandle(h, windows.FileRenameInfoEx, &buf[0], uint32(len(buf)))
		if attempt == 20 || !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return err
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return !errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	state, err := windows.WaitForSingleObject(h, 0)
	return err != nil || state != windows.WAIT_OBJECT_0
}

// DefaultRoot uses the Windows known folder, not environment-controlled paths.
func DefaultRoot() (string, error) {
	base, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Programs", "Mio"), nil
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
