package desktopupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Discover walks up from the setup file to the nearest repository .local
// containing both original Pi paths. It neither opens nor copies model data.
func Discover(setupPath string) (Paths, error) {
	if !localPath(setupPath) {
		return Paths{}, ErrInstall
	}
	for dir := filepath.Dir(setupPath); ; dir = filepath.Dir(dir) {
		if strings.EqualFold(filepath.Base(dir), ".local") {
			paths := Paths{
				Source:   filepath.Join(dir, "mio-windows-releases", "latest"),
				PiRoot:   filepath.Join(dir, "roam", "node_modules", "@earendil-works", "pi-roam"),
				PiModels: filepath.Join(dir, "pi-roam", "models.json"),
			}
			return paths, validatePi(paths)
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return Paths{}, ErrInstall
}

func validatePi(p Paths) error {
	if err := checkPath(p.PiRoot, true); err != nil {
		return err
	}
	if err := checkPath(filepath.Join(p.PiRoot, "package.json"), false); err != nil {
		return err
	}
	return checkPath(p.PiModels, false)
}

// Install publishes a fresh directory only after the archive has been verified
// and extracted. Existing directories are never adopted or overwritten.
func Install(ctx context.Context, root string, paths Paths, r Release, archive io.ReaderAt, stub io.Reader, key ed25519.PublicKey) error {
	if err := VerifyRelease(r, key); err != nil {
		return err
	}
	if !localPath(root) || validatePaths(paths, root) != nil {
		return ErrInstall
	}
	if err := validatePi(paths); err != nil {
		return err
	}
	if err := checkPath(paths.Source, true); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		return ErrInstall
	}
	parent := filepath.Dir(root)
	if err := checkPath(parent, true); errors.Is(err, os.ErrNotExist) {
		if err = checkPath(filepath.Dir(parent), true); err != nil {
			return err
		}
		if err = os.Mkdir(parent, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
	}
	if err := checkPath(parent, true); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".mio-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err = os.Mkdir(filepath.Join(work, versionsDir), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(work, LauncherName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	sha := sha256.New()
	const maxStub = 32 << 20
	n, err := io.Copy(io.MultiWriter(f, sha), contextReader{ctx, io.LimitReader(stub, maxStub+1)})
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if n <= 0 || n > maxStub {
		return ErrInstall
	}
	rec := recordFor(paths, key, hex.EncodeToString(sha.Sum(nil)))
	m := Manager{root: work, rec: rec, pub: key}
	v, err := m.stage(ctx, archive, r, nil)
	if err != nil {
		return err
	}
	if err = writeJSON(filepath.Join(work, InstallRecordName), rec); err != nil {
		return err
	}
	if err = m.save(installState{Current: v, Floor: v.Version, Owned: []versionRef{v}}); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(work, root)
}

// CanUninstall is a nonmutating check of ownership, not an execution lock.
func CanUninstall(root string, key ed25519.PublicKey) error {
	m, err := readManager(root, "", key)
	if err != nil {
		return err
	}
	s, err := m.state()
	if err != nil {
		return err
	}
	if s.Running != nil && processAlive(s.Running.PID) {
		return ErrBusy
	}
	return nil
}

// Uninstall removes unchanged files from verified receipts, not entire trees.
// detach removes only owned shell entries while this install is locked.
func Uninstall(root string, key ed25519.PublicKey, detach func() error) error {
	m, err := readManager(root, "", key)
	if err != nil {
		return err
	}
	releaseRun, err := tryLock(filepath.Join(root, runLock))
	if err != nil {
		return err
	}
	defer releaseRun()
	releaseWrite, err := m.mutation()
	if err != nil {
		return err
	}
	defer releaseWrite()
	s, err := m.state()
	if err != nil {
		return err
	}
	if s.Running != nil && processAlive(s.Running.PID) {
		return ErrBusy
	}
	if detach != nil {
		if err = detach(); err != nil {
			return err
		}
	}
	s.Uninstalling = true
	if err = m.save(s); err != nil {
		return err
	}
	remaining := append([]versionRef(nil), s.Owned...)
	// Keep receipts until all relevant file deletions have completed. A retry
	// can skip a version already removed by an interrupted invocation.
	for _, v := range remaining {
		if err = m.removeVersion(v); err != nil {
			return err
		}
	}
	stub := filepath.Join(root, LauncherName)
	if info, e := os.Lstat(stub); e == nil {
		if checkFile(context.Background(), stub, installedFile{Size: info.Size(), SHA: m.rec.LauncherSHA}) == nil {
			if err = os.Remove(stub); err != nil {
				return err
			}
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		return e
	}
	for _, name := range []string{stateName, InstallRecordName} {
		if err = os.Remove(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	releaseWrite()
	releaseRun()
	_ = os.Remove(filepath.Join(root, writeLock))
	_ = os.Remove(filepath.Join(root, runLock))
	_ = os.Remove(filepath.Join(root, versionsDir))
	_ = os.Remove(root) // non-empty directories intentionally remain
	return nil
}

func (m *Manager) removeVersion(v versionRef) error {
	base := m.versionDir(v)
	receipt := filepath.Join(base, inventoryName)
	if _, err := os.Lstat(receipt); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	inv, err := m.inventory(v)
	if err != nil {
		return err
	}
	dirs := map[string]bool{}
	for _, item := range inv.Files {
		if !safeName(item.Name) || item.Size < 0 || item.Size > maxFile || !digestPattern.MatchString(item.SHA) {
			return ErrInstall
		}
		p := filepath.Join(base, filepath.FromSlash(item.Name))
		for dir := filepath.Dir(p); dir != base; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
		// A file with unexpected content or a reparse point is not ours to remove.
		if checkFile(context.Background(), p, item) != nil {
			continue
		}
		if err = os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err = os.Remove(receipt); err != nil {
		return err
	}
	ordered := make([]string, 0, len(dirs))
	for d := range dirs {
		ordered = append(ordered, d)
	}
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
	for _, d := range ordered {
		if checkPath(d, true) == nil {
			_ = os.Remove(d)
		}
	}
	_ = os.Remove(base)
	return nil
}
