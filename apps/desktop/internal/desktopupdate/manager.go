package desktopupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

func Open() (*Manager, error) {
	root, id := os.Getenv(InstallRootEnv), os.Getenv(StartIDEnv)
	if root == "" || id == "" {
		return nil, ErrNotInstalled
	}
	if !validID(id) {
		return nil, ErrInstall
	}
	want, err := DefaultRoot()
	if err != nil || !under(root, want) || !under(want, root) {
		return nil, ErrInstall
	}
	return readManager(root, id, nil)
}

// Status exposes only release metadata, not private installation paths.
type Status struct {
	Current, Previous *Release
	RolledBack        string
}

func (m *Manager) Status() (Status, error) {
	s, err := m.state()
	if err != nil {
		return Status{}, err
	}
	current, err := m.inventory(s.Current)
	if err != nil {
		return Status{}, err
	}
	result := Status{Current: &current.Release, RolledBack: s.Failed}
	if prev, e := m.inventory(s.Previous); e == nil {
		result.Previous = &prev.Release
	}
	return result, nil
}

func (m *Manager) Check(ctx context.Context) (*Release, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := m.state()
	if err != nil {
		return nil, err
	}
	p := filepath.Join(m.rec.Paths.Source, ManifestName)
	if err = checkPath(p, false); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	f, err := openSharedRead(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r, err := ReadRelease(contextReader{ctx, f}, m.pub)
	if err != nil {
		return nil, err
	}
	if !newer(r.Version, s.Floor) || r.Version == s.Failed || r.Version == s.Current.Version {
		return nil, nil
	}
	return &r, nil
}

// Prepared is an opaque reference to a version staged by this install.
type Prepared struct {
	ref  versionRef
	root string
}

func (m *Manager) active(s installState) bool {
	return !s.Uninstalling && s.Running != nil && s.Running.ID == m.id && !s.Running.Reverted && s.Trial == nil
}

func (m *Manager) Prepare(ctx context.Context, r *Release) (*Prepared, error) {
	if r == nil {
		return nil, ErrRelease
	}
	release := *r
	if err := VerifyRelease(release, m.pub); err != nil {
		return nil, err
	}
	unlock, err := m.mutation()
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := m.state()
	if err != nil {
		return nil, err
	}
	if !m.active(s) || s.Pending != nil {
		return nil, ErrBusy
	}
	if !newer(release.Version, s.Floor) || release.Version == s.Failed {
		return nil, ErrStale
	}
	p := filepath.Join(m.rec.Paths.Source, ArchiveName)
	if err = checkPath(p, false); err != nil {
		return nil, err
	}
	a, err := openSharedRead(p)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	info, err := a.Stat()
	if err != nil || info.Size() != release.Size {
		return nil, ErrArchive
	}
	defer m.phase(Progress{Phase: "idle"})
	v, err := m.stage(ctx, a, release, s.Owned)
	if err != nil {
		return nil, err
	}
	if !s.owns(v) {
		s.Owned = append(s.Owned, v)
		if err = m.save(s); err != nil {
			return nil, errors.Join(err, m.removeVersion(v))
		}
	}
	return &Prepared{v, m.root}, nil
}

type meter struct {
	m        *Manager
	n, total int64
}

func (p *meter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	p.m.phase(Progress{"copy", p.n, p.total})
	return len(b), nil
}

func (m *Manager) stage(ctx context.Context, a io.ReaderAt, r Release, owned []versionRef) (versionRef, error) {
	var v versionRef
	if err := VerifyRelease(r, m.pub); err != nil {
		return v, err
	}
	for _, already := range owned {
		if already.Version == r.Version && already.Digest == r.SHA256 {
			inv, err := m.inventory(already)
			if err != nil || inv.Release != r {
				return v, ErrStale
			}
			return already, m.verifyVersion(ctx, already)
		}
	}
	base := filepath.Join(m.root, versionsDir)
	if err := checkPath(base, true); err != nil {
		return v, err
	}
	work, err := os.MkdirTemp(m.root, ".mio-stage-")
	if err != nil {
		return v, err
	}
	defer os.RemoveAll(work)
	zipFile, err := os.OpenFile(filepath.Join(work, ArchiveName), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return v, err
	}
	defer zipFile.Close()
	m.phase(Progress{"copy", 0, r.Size})
	n, err := io.Copy(io.MultiWriter(zipFile, &meter{m: m, total: r.Size}), contextReader{ctx, io.NewSectionReader(a, 0, r.Size+1)})
	if err != nil {
		return v, err
	}
	if n != r.Size {
		return v, ErrArchive
	}
	m.phase(Progress{Phase: "verify"})
	if err = verifyDigest(ctx, zipFile, r, m.pub); err != nil {
		return v, err
	}
	dest := filepath.Join(work, "version")
	if err = os.Mkdir(dest, 0700); err != nil {
		return v, err
	}
	m.phase(Progress{Phase: "extract"})
	files, err := extract(ctx, zipFile, r.Size, dest)
	if err != nil {
		return v, err
	}
	invPath := filepath.Join(dest, inventoryName)
	if err = writeJSON(invPath, inventory{r, files}); err != nil {
		return v, err
	}
	b, err := os.ReadFile(invPath)
	if err != nil {
		return v, err
	}
	h := sha256.Sum256(b)
	v = versionRef{r.Version, r.SHA256, hex.EncodeToString(h[:])}
	target := m.versionDir(v)
	if _, err = os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		return v, ErrInstall
	}
	return v, os.Rename(dest, target)
}

func (m *Manager) RequestSwitch(ctx context.Context, p *Prepared) error {
	if p == nil || p.root != m.root {
		return ErrStale
	}
	return m.request(ctx, p.ref, "")
}

func (m *Manager) RequestRollback(ctx context.Context, expectedVersion string) error {
	if !versionPattern.MatchString(expectedVersion) {
		return ErrStale
	}
	return m.request(ctx, versionRef{}, expectedVersion)
}

func (m *Manager) request(ctx context.Context, v versionRef, rollback string) error {
	unlock, err := m.mutation()
	if err != nil {
		return err
	}
	defer unlock()
	s, err := m.state()
	if err != nil {
		return err
	}
	if !m.active(s) || s.Pending != nil {
		return ErrBusy
	}
	if rollback != "" {
		v = s.Previous
		if v.Version != rollback {
			return ErrStale
		}
	} else if !newer(v.Version, s.Floor) || v.Version == s.Failed {
		return ErrStale
	}
	if !s.owns(v) {
		return ErrStale
	}
	if err = m.verifyVersion(ctx, v); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	s.Pending = &switchRequest{m.id, v, time.Now().Add(exitBudget), rollback != ""}
	return m.save(s)
}

// ConfirmStart proves that this boot reached the app's actual readiness point.
// The initial version and subsequent ordinary starts require no proof.
func (m *Manager) ConfirmStart() error {
	return m.mutate(func(s *installState) error {
		if s.Running == nil || s.Running.ID != m.id {
			return ErrStale
		}
		if s.Trial == nil {
			if s.Running.Reverted {
				return ErrStale
			}
			return nil
		}
		if time.Now().After(s.Trial.Deadline) {
			return ErrStale
		}
		if newer(s.Current.Version, s.Floor) {
			s.Floor = s.Current.Version
		}
		s.Trial = nil
		s.Failed = ""
		return nil
	})
}

// ConfirmStart is also available without retaining the manager at startup.
func ConfirmStart() error {
	m, err := Open()
	if errors.Is(err, ErrNotInstalled) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.ConfirmStart()
}
