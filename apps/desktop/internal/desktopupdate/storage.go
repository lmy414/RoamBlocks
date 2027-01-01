package desktopupdate

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	LauncherName      = "Mio.exe"
	InstallRootEnv    = "MIO_DESKTOP_INSTALL_ROOT"
	StartIDEnv        = "MIO_DESKTOP_START_ID"
	InstallRecordName = "install.json"
	stateName         = "state.json"
	runLock           = "run.lock"
	writeLock         = "write.lock"
	versionsDir       = "versions"
	maxInventory      = 40 << 20
	startBudget       = 90 * time.Second
	exitBudget        = 90 * time.Second
)

// Paths records locations only, never the contents of Pi's model settings.
type Paths struct {
	Source   string `json:"source"`
	PiRoot   string `json:"piRoot"`
	PiModels string `json:"piModels"`
}

type installRecord struct {
	Product     string `json:"product"`
	Paths       Paths  `json:"paths"`
	PublicKey   string `json:"publicKey"`
	LauncherSHA string `json:"launcherSHA256"`
}

const productID = "RoamBlocks.Mio.Windows"

type versionRef struct {
	Version   string `json:"version"`
	Digest    string `json:"digest"`
	Inventory string `json:"inventory"`
}

func (v versionRef) valid() bool {
	return versionPattern.MatchString(v.Version) && digestPattern.MatchString(v.Digest) && digestPattern.MatchString(v.Inventory)
}
func (v versionRef) folder() string { return v.Version + "-" + v.Digest }

type switchRequest struct {
	ID       string     `json:"id"`
	To       versionRef `json:"to"`
	Deadline time.Time  `json:"deadline"`
	Rollback bool       `json:"rollback"`
}

type trial struct {
	RestorePrevious versionRef `json:"restorePrevious"`
	ID              string     `json:"id"`
	Deadline        time.Time  `json:"deadline"`
}

type runInfo struct {
	ID       string    `json:"id"`
	PID      int       `json:"pid"`
	Started  time.Time `json:"started"`
	Reverted bool      `json:"reverted,omitempty"`
	Restart  bool      `json:"restart,omitempty"`
}

type installState struct {
	Current      versionRef     `json:"current"`
	Previous     versionRef     `json:"previous"`
	Failed       string         `json:"failed,omitempty"`
	Floor        string         `json:"floor"`
	Owned        []versionRef   `json:"owned"`
	Running      *runInfo       `json:"running,omitempty"`
	Pending      *switchRequest `json:"pending,omitempty"`
	Trial        *trial         `json:"trial,omitempty"`
	Uninstalling bool           `json:"uninstalling,omitempty"`
}

func (s installState) valid() bool {
	if len(s.Owned) > 4096 || !s.Current.valid() || !s.owns(s.Current) || !versionPattern.MatchString(s.Floor) || (s.Failed != "" && !versionPattern.MatchString(s.Failed)) {
		return false
	}
	if s.Previous != (versionRef{}) && (s.Previous == s.Current || !s.owns(s.Previous)) {
		return false
	}
	if s.Trial == nil && newer(s.Current.Version, s.Floor) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range s.Owned {
		if !v.valid() || seen[v.folder()] {
			return false
		}
		seen[v.folder()] = true
	}
	if s.Running != nil && (!validID(s.Running.ID) || s.Running.PID <= 0 || s.Running.Started.IsZero()) {
		return false
	}
	if s.Pending != nil && (s.Running == nil || s.Pending.ID != s.Running.ID || !s.owns(s.Pending.To) || s.Pending.To == s.Current || s.Pending.Deadline.IsZero()) {
		return false
	}
	if s.Trial != nil && (s.Running == nil || s.Trial.ID != s.Running.ID || s.Trial.Deadline.IsZero() || s.Previous == (versionRef{}) || s.Trial.RestorePrevious != (versionRef{}) && !s.owns(s.Trial.RestorePrevious)) {
		return false
	}
	return true
}
func (s installState) owns(v versionRef) bool { return v.valid() && slices.Contains(s.Owned, v) }
func validID(id string) bool                  { return digestPattern.MatchString(id) }

type Manager struct {
	root     string
	id       string
	rec      installRecord
	pub      ed25519.PublicKey
	mu       sync.Mutex
	progress Progress
}

// Progress is an in-process snapshot of the current Prepare operation.
type Progress struct {
	Phase        string
	Bytes, Total int64
}

func (m *Manager) Progress() Progress {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.progress.Phase == "" {
		return Progress{Phase: "idle"}
	}
	return m.progress
}
func (m *Manager) phase(p Progress) { m.mu.Lock(); m.progress = p; m.mu.Unlock() }

func checkPath(p string, dir bool) error {
	if !localPath(p) {
		return ErrInstall
	}
	// Reject all junctions, including ancestors, before using ordinary file APIs.
	for at := p; ; at = filepath.Dir(at) {
		info, err := os.Lstat(at)
		if err != nil {
			return err
		}
		if (at != p || dir) && !info.IsDir() || at == p && !dir && !info.Mode().IsRegular() {
			return ErrInstall
		}
		rp, err := reparse(at)
		if err != nil {
			return err
		}
		if rp {
			return ErrInstall
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	return nil
}

func under(child, parent string) bool {
	a := strings.ToLower(filepath.Clean(child))
	b := strings.ToLower(filepath.Clean(parent))
	return a == b || strings.HasPrefix(a, strings.TrimRight(b, `\`)+`\`)
}

func validatePaths(paths Paths, root string) error {
	for _, p := range []string{paths.Source, paths.PiRoot, paths.PiModels} {
		if !localPath(p) || under(p, root) || under(root, p) {
			return ErrInstall
		}
	}
	return nil
}

func loadJSON(p string, limit int64, out any) error {
	if err := checkPath(p, false); err != nil {
		return err
	}
	f, err := openSharedRead(p)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, e := f.Stat(); e != nil || info.Size() > limit {
		return ErrInstall
	}
	d := json.NewDecoder(io.LimitReader(f, limit+1))
	d.DisallowUnknownFields()
	if d.Decode(out) != nil || d.InputOffset() > limit {
		return ErrInstall
	}
	var trailing any
	if d.Decode(&trailing) != io.EOF {
		return ErrInstall
	}
	return nil
}

func writeJSON(p string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".mio-write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return replaceFile(f.Name(), p)
}

func readManager(root, id string, key ed25519.PublicKey) (*Manager, error) {
	var rec installRecord
	if err := loadJSON(filepath.Join(root, InstallRecordName), MaxManifest, &rec); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotInstalled
		}
		return nil, err
	}
	pub, err := ParsePublicKey(rec.PublicKey)
	if err != nil || rec.Product != productID || !digestPattern.MatchString(rec.LauncherSHA) || validatePaths(rec.Paths, root) != nil || key != nil && !bytes.Equal(pub, key) {
		return nil, ErrInstall
	}
	return &Manager{root: root, id: id, rec: rec, pub: pub}, nil
}

func (m *Manager) state() (installState, error) {
	var s installState
	if err := loadJSON(filepath.Join(m.root, stateName), MaxManifest, &s); err != nil {
		return s, err
	}
	if !s.valid() {
		return s, ErrInstall
	}
	return s, nil
}
func (m *Manager) save(s installState) error {
	if !s.valid() {
		return ErrInstall
	}
	return writeJSON(filepath.Join(m.root, stateName), s)
}

func (m *Manager) mutation() (func(), error) { return tryLock(filepath.Join(m.root, writeLock)) }
func (m *Manager) versionDir(v versionRef) string {
	return filepath.Join(m.root, versionsDir, v.folder())
}

func (m *Manager) inventory(v versionRef) (inventory, error) {
	var inv inventory
	p := filepath.Join(m.versionDir(v), inventoryName)
	if !v.valid() || checkPath(p, false) != nil {
		return inv, ErrInstall
	}
	f, err := openSharedRead(p)
	if err != nil {
		return inv, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxInventory+1))
	if err != nil || len(b) > maxInventory {
		return inv, ErrInstall
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != v.Inventory || json.Unmarshal(b, &inv) != nil || VerifyRelease(inv.Release, m.pub) != nil || inv.Release.Version != v.Version || inv.Release.SHA256 != v.Digest || len(inv.Files) > maxEntries {
		return inv, ErrInstall
	}
	return inv, nil
}

func checkFile(ctx context.Context, p string, item installedFile) error {
	if err := checkPath(p, false); err != nil {
		return err
	}
	f, err := openSharedRead(p)
	if err != nil {
		return err
	}
	defer f.Close()
	d, err := archiveDigest(ctx, f, item.Size)
	if err != nil || d != item.SHA {
		return ErrInstall
	}
	return nil
}

func (m *Manager) verifyVersion(ctx context.Context, v versionRef) error {
	inv, err := m.inventory(v)
	if err != nil {
		return err
	}
	files := make(map[string]installedFile, len(inv.Files))
	for _, item := range inv.Files {
		if !safeName(item.Name) || item.Size < 0 || item.Size > maxFile || !digestPattern.MatchString(item.SHA) {
			return ErrInstall
		}
		if _, ok := files[item.Name]; ok {
			return ErrInstall
		}
		files[item.Name] = item
	}
	for _, name := range requiredFiles {
		if _, ok := files[name]; !ok {
			return ErrInstall
		}
	}
	base := m.versionDir(v)
	err = filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		rp, err := reparse(p)
		if err != nil || rp {
			return ErrInstall
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == inventoryName {
			return nil
		}
		item, exists := files[rel]
		if !exists {
			return ErrInstall
		}
		if err = checkFile(ctx, p, item); err != nil {
			return err
		}
		delete(files, rel)
		return nil
	})
	if err != nil {
		return err
	}
	if len(files) != 0 {
		return ErrInstall
	}
	return nil
}

func recordFor(paths Paths, key ed25519.PublicKey, sha string) installRecord {
	return installRecord{productID, paths, base64.StdEncoding.EncodeToString(key), sha}
}
