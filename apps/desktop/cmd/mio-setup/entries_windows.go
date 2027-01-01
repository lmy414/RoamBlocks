//go:build windows && amd64

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\RoamBlocks.Mio.Windows`

var errEntries = errors.New("Mio 快捷方式或卸载入口不可用，未覆盖现有项目")

type shellEntries struct{ links []string }

func defaultEntries() (shellEntries, error) {
	var out shellEntries
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_Desktop} {
		p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		if err != nil || !localShellDir(p) {
			return shellEntries{}, errEntries
		}
		l := filepath.Join(p, "Mio.lnk")
		if !containsPath(out.links, l) {
			out.links = append(out.links, l)
		}
	}
	return out, nil
}

func containsPath(paths []string, value string) bool {
	for _, p := range paths {
		if strings.EqualFold(p, value) {
			return true
		}
	}
	return false
}

func localShellDir(dir string) bool {
	volume := filepath.VolumeName(dir)
	if len(volume) != 2 || volume[1] != ':' || filepath.Clean(dir) != dir {
		return false
	}
	drive, _ := windows.UTF16PtrFromString(volume + `\`)
	if windows.GetDriveType(drive) != windows.DRIVE_FIXED {
		return false
	}
	for at := dir; ; at = filepath.Dir(at) {
		ptr, err := windows.UTF16PtrFromString(`\\?\` + at)
		if err != nil {
			return false
		}
		a, err := windows.GetFileAttributes(ptr)
		if err != nil || a&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || a&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
		if filepath.Dir(at) == at {
			return true
		}
	}
}

func shortcutLink(dest, target, root string) error {
	dir := filepath.Dir(dest)
	if !localShellDir(dir) {
		return errEntries
	}
	tmp, err := os.MkdirTemp(dir, ".mio-link-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	path := filepath.Join(tmp, "Mio.lnk")
	if err = writeLink(path, target, root); err != nil {
		return err
	}
	return publishOutput(path, dest)
}

func removeOwnedLink(path, target string) error {
	for i := 0; i < 10; i++ {
		err := removeOwnedLinkOnce(path, target)
		if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			return err
		}
		if i == 9 {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

func removeOwnedLinkOnce(path, target string) error {
	// Deny writes and replacement until we finish checking or deleting this
	// exact file. Do not unlink the pathname after releasing the handle.
	h, err := openLocalShellFile(path, windows.GENERIC_READ|windows.DELETE, windows.FILE_SHARE_READ)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, errLink) {
		return nil
	}
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	actual, err := readLink(f)
	if err != nil {
		return nil
	}
	_, err = withSameLauncherFile(actual, target, func() error {
		remove := byte(1) // FILE_DISPOSITION_INFO.DeleteFile
		return windows.SetFileInformationByHandle(h, windows.FileDispositionInfo, &remove, 1)
	})
	return err
}

func (e shellEntries) register(root string) (err error) {
	key, existed, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if existed {
		return errEntries
	}
	target := filepath.Join(root, desktopupdate.LauncherName)
	made := make([]string, 0, len(e.links))
	defer func() {
		if err != nil {
			for _, p := range made {
				err = errors.Join(err, removeOwnedLink(p, target))
			}
			_ = key.Close()
			err = errors.Join(err, registry.DeleteKey(registry.CURRENT_USER, uninstallKey))
		}
	}()
	for _, link := range e.links {
		if err = shortcutLink(link, target, root); err != nil {
			return err
		}
		made = append(made, link)
	}
	for k, v := range map[string]string{"DisplayName": "Mio", "Publisher": "Mio", "DisplayIcon": target, "InstallLocation": root, "UninstallString": `"` + target + `" --uninstall`} {
		if err = key.SetStringValue(k, v); err != nil {
			return err
		}
	}
	if err = key.SetDWordValue("NoModify", 1); err != nil {
		return err
	}
	return key.SetDWordValue("NoRepair", 1)
}

func (e shellEntries) detach(root string) error {
	target := filepath.Join(root, desktopupdate.LauncherName)
	for _, p := range e.links {
		if err := removeOwnedLink(p, target); err != nil {
			return err
		}
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	location, _, locErr := key.GetStringValue("InstallLocation")
	command, _, cmdErr := key.GetStringValue("UninstallString")
	_ = key.Close()
	if locErr != nil || cmdErr != nil || !strings.EqualFold(location, root) || command != `"`+target+`" --uninstall` {
		return nil
	}
	return registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
}
