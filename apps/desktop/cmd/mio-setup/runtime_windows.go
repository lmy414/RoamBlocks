//go:build windows && amd64

package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
	"golang.org/x/sys/windows"
)

var messageBoxW = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

func dialog(text string, flags uintptr) uintptr {
	title, _ := windows.UTF16PtrFromString("Mio")
	body, _ := windows.UTF16PtrFromString(text)
	ret, _, _ := messageBoxW.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), flags)
	return ret
}

func showError(err error) {
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	switch {
	case errors.Is(err, desktopupdate.ErrBusy):
		dialog(desktopupdate.ErrBusy.Error()+"。请先正常关闭 Mio，再试一次。", 0x30)
	default:
		dialog("操作未完成。\n"+err.Error(), 0x10)
	}
}

func publishOutput(from, to string) error {
	a, e := windows.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	b, e := windows.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	return windows.MoveFileEx(a, b, windows.MOVEFILE_WRITE_THROUGH)
}

func runtimeCommand(args []string, key ed25519.PublicKey) error {
	root, err := desktopupdate.DefaultRoot()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe = filepath.Clean(exe)
	launcher := filepath.Join(root, desktopupdate.LauncherName)
	if len(args) == 2 && args[0] == "--finish-uninstall" {
		return finishUninstall(exe, root, args[1], key)
	}
	if strings.EqualFold(exe, launcher) {
		if len(args) == 0 {
			return desktopupdate.Launch(root, key)
		}
		if len(args) == 1 && args[0] == "--uninstall" {
			if err = desktopupdate.CanUninstall(root, key); err != nil {
				return err
			}
			if dialog("卸载 Mio？会保留会话数据、更新源和 Pi 设置。", 0x124) != 6 {
				return nil
			}
			return beginUninstall(launcher)
		}
		return desktopupdate.ErrInstall
	}
	if len(args) != 0 {
		return desktopupdate.ErrInstall
	}
	return firstInstall(exe, root, key)
}

func firstInstall(exe, root string, key ed25519.PublicKey) error {
	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := readBundle(f, key)
	if err != nil {
		return err
	}
	if b == nil {
		return errBundle
	}
	if _, err = os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		return errors.New("Mio 已安装，或安装目录已被占用。已安装时请在应用内更新。")
	}
	paths, err := desktopupdate.Discover(exe)
	if err != nil {
		return errors.New("找不到 Pi 包和模型设置，请从仓库的本机发布目录打开安装包。")
	}
	entries, err := defaultEntries()
	if err != nil {
		return err
	}
	if dialog("安装 Mio "+b.release.Version+"？\n\n安装位置：%LOCALAPPDATA%\\Programs\\Mio", 0x124) != 6 {
		return nil
	}
	if err = desktopupdate.Install(context.Background(), root, paths, b.release, b.zip, b.stub, key); err != nil {
		return err
	}
	if err = entries.register(root); err != nil {
		// register unwinds entries it just created. No other shortcuts are touched.
		return errors.Join(err, desktopupdate.Uninstall(root, key, nil))
	}
	// The install window is no longer needed. The stable launcher owns its child.
	return launchShortcut(root)
}

func launchShortcut(root string) error {
	cmd := exec.Command(filepath.Join(root, desktopupdate.LauncherName))
	cmd.Dir = root
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func beginUninstall(launcher string) error {
	dir, err := os.MkdirTemp("", "mio-uninstall-")
	if err != nil {
		return err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(dir)
		}
	}()
	f, err := os.Open(launcher)
	if err != nil {
		return err
	}
	defer f.Close()
	exe := filepath.Join(dir, "Mio-Uninstall.exe")
	out, err := os.OpenFile(exe, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(f, maxStub+1))
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	if n == 0 || n > maxStub {
		return errStub
	}
	var parent windows.Handle
	if err = windows.DuplicateHandle(windows.CurrentProcess(), windows.CurrentProcess(), windows.CurrentProcess(), &parent, windows.SYNCHRONIZE, true, 0); err != nil {
		return err
	}
	defer windows.CloseHandle(parent)
	cmd := exec.Command(exe, "--finish-uninstall", strconv.FormatUint(uint64(parent), 10))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(parent)}}
	if err = cmd.Start(); err != nil {
		return err
	}
	success = true
	return cmd.Process.Release()
}

func finishUninstall(exe, root, handle string, key ed25519.PublicKey) error {
	dir := filepath.Dir(exe)
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil || !strings.EqualFold(parent, temp) || filepath.Base(exe) != "Mio-Uninstall.exe" || !strings.HasPrefix(filepath.Base(dir), "mio-uninstall-") {
		return desktopupdate.ErrInstall
	}
	h, err := strconv.ParseUint(handle, 10, 64)
	if err != nil || h == 0 || h == ^uint64(0) {
		return desktopupdate.ErrInstall
	}
	p := windows.Handle(h)
	result, err := windows.WaitForSingleObject(p, 30_000)
	_ = windows.CloseHandle(p)
	if err != nil || result != windows.WAIT_OBJECT_0 {
		return desktopupdate.ErrBusy
	}
	// Verified temporary copy, not the installed executable, is still running.
	defer removeRunningCopy(exe, dir)
	entries, err := defaultEntries()
	if err != nil {
		return err
	}
	if err = desktopupdate.Uninstall(root, key, func() error { return entries.detach(root) }); err != nil {
		return err
	}
	dialog("已卸载 Mio。会话数据和 Pi 设置已保留。", 0x40)
	return nil
}

func removeRunningCopy(exe, dir string) {
	path, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return
	}
	h, err := windows.CreateFile(path, windows.DELETE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return
	}
	flags := uint32(3) // FILE_DISPOSITION_DELETE | FILE_DISPOSITION_POSIX_SEMANTICS
	_ = windows.SetFileInformationByHandle(h, windows.FileDispositionInfoEx, (*byte)(unsafe.Pointer(&flags)), 4)
	_ = windows.CloseHandle(h)
	_ = os.Remove(dir)
}
