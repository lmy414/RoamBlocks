//go:build windows && amd64

package desktopupdate

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type testInstallation struct {
	root, repo, business string
	paths                Paths
	pub                  ed25519.PublicKey
	secret               ed25519.PrivateKey
	m                    *Manager
}

func writeFixture(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func newTestInstallation(t *testing.T) testInstallation {
	t.Helper()
	base := t.TempDir()
	repo := filepath.Join(base, "repo", ".local")
	setup := filepath.Join(repo, "mio-windows-releases", "1.0.0", "installer", "Mio-Setup.exe")
	model := filepath.Join(repo, "pi-roam", "models.json")
	writeFixture(t, model, "synthetic model source")
	writeFixture(t, filepath.Join(repo, "roam", "node_modules", "@earendil-works", "pi-roam", "package.json"), "{}")
	paths, err := Discover(setup)
	if err != nil {
		t.Fatal(err)
	}
	if paths.PiModels != model || filepath.Base(paths.Source) != "latest" {
		t.Fatal("unexpected recorded paths")
	}
	business := filepath.Join(base, "Mio", "service-data", "records.json")
	writeFixture(t, business, "existing session")
	pub, secret := fixtureKey(t)
	r, a := fixtureRelease(t, "1.0.0", secret)
	root := filepath.Join(base, "Programs", "Mio")
	if err = Install(t.Context(), root, paths, r, a, strings.NewReader("synthetic stable stub"), pub); err != nil {
		t.Fatal(err)
	}
	if err = Install(t.Context(), root, paths, r, a, strings.NewReader("other stub"), pub); !errors.Is(err, ErrInstall) {
		t.Fatalf("install overwrite: %v", err)
	}
	m, err := readManager(root, "", pub)
	if err != nil {
		t.Fatal(err)
	}
	return testInstallation{root, repo, business, paths, pub, secret, m}
}

func (x testInstallation) publish(t *testing.T, v string) Release {
	t.Helper()
	r, a := fixtureRelease(t, v, x.secret)
	b, err := io.ReadAll(io.NewSectionReader(a, 0, r.Size))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(x.paths.Source, ArchiveName), string(b))
	manifest, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(x.paths.Source, ManifestName), string(manifest))
	return r
}

type testChild struct {
	done        chan error
	id, version string
}

func (c testChild) PID() int    { return os.Getpid() }
func (c testChild) Wait() error { return <-c.done }

func (x testInstallation) run(t *testing.T, budget time.Duration) (chan testChild, chan error) {
	t.Helper()
	launched := make(chan testChild, 8)
	done := make(chan error, 1)
	stopped := make(chan struct{})
	var mu sync.Mutex
	var active chan error
	cancel := make(chan struct{})
	t.Cleanup(func() {
		close(cancel)
		mu.Lock()
		if active != nil {
			select {
			case active <- errors.New("test cleanup"):
			default:
			}
		}
		mu.Unlock()
		select {
		case <-stopped:
		case <-time.After(20 * time.Second):
			t.Error("模拟引导器未退出")
		}
	})
	go func() {
		defer close(stopped)
		done <- x.m.launch(func(dir string, env []string) (childProcess, error) {
			if !strings.HasPrefix(dir, x.root+string(filepath.Separator)) {
				return nil, ErrInstall
			}
			id := ""
			for _, v := range env {
				if k, val, _ := strings.Cut(v, "="); k == StartIDEnv {
					id = val
				}
			}
			c := testChild{make(chan error, 1), id, strings.Split(filepath.Base(dir), "-")[0]}
			mu.Lock()
			active = c.done
			mu.Unlock()
			select {
			case <-cancel:
				select {
				case c.done <- errors.New("test cleanup"):
				default:
				}
			default:
			}
			launched <- c
			return c, nil
		}, budget)
	}()
	return launched, done
}

func recv[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("等待启动超时")
	}
	var zero T
	return zero
}

func (x testInstallation) next(t *testing.T, launch <-chan testChild, want string) (*Manager, testChild) {
	t.Helper()
	child := recv(t, launch)
	if child.version != want {
		t.Fatalf("started %s, expected %s", child.version, want)
	}
	m, err := readManager(x.root, child.id, x.pub)
	if err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if s, e := m.state(); e == nil && s.Running != nil && s.Running.ID == child.id {
			return m, child
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("启动事务未落盘")
	return nil, child
}

func checkStatus(t *testing.T, m *Manager, current, previous, failed string) {
	t.Helper()
	s, err := m.Status()
	if err != nil {
		t.Fatal(err)
	}
	prev := ""
	if s.Previous != nil {
		prev = s.Previous.Version
	}
	if s.Current.Version != current || prev != previous || s.RolledBack != failed {
		t.Fatalf("got current=%s previous=%s failed=%s", s.Current.Version, prev, s.RolledBack)
	}
}

func queue(t *testing.T, m *Manager, expected string) *Prepared {
	t.Helper()
	r, err := m.Check(t.Context())
	if err != nil || r == nil || r.Version != expected {
		t.Fatalf("update offer %v %v", r, err)
	}
	p, err := m.Prepare(t.Context(), r)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if err = m.RequestSwitch(t.Context(), p); err != nil {
		t.Fatalf("request switch: %v", err)
	}
	return p
}

func TestInstallSwitchAndExplicitRollback(t *testing.T) {
	x := newTestInstallation(t)
	x.publish(t, "1.1.0")
	launches, done := x.run(t, startBudget)
	old, child := x.next(t, launches, "1.0.0")
	r, err := old.Check(t.Context())
	if err != nil || r == nil {
		t.Fatalf("check: %v", err)
	}
	unlock, err := old.mutation()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = old.Prepare(t.Context(), r); !errors.Is(err, ErrBusy) {
		t.Fatalf("parallel prepare: %v", err)
	}
	unlock()
	p, err := old.Prepare(t.Context(), r)
	if err != nil {
		t.Fatal(err)
	}
	checkStatus(t, old, "1.0.0", "", "")
	select {
	case <-launches:
		t.Fatal("准备阶段切换了应用")
	default:
	}
	if err = old.RequestSwitch(t.Context(), p); err != nil {
		t.Fatal(err)
	}
	if err = old.RequestSwitch(t.Context(), p); !errors.Is(err, ErrBusy) {
		t.Fatalf("duplicate switch: %v", err)
	}
	checkStatus(t, old, "1.0.0", "", "")
	child.done <- nil
	now, updated := x.next(t, launches, "1.1.0")
	if err = now.ConfirmStart(); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, now, "1.1.0", "1.0.0", "")
	if err = now.RequestRollback(t.Context(), "0.9.0"); !errors.Is(err, ErrStale) {
		t.Fatalf("foreign rollback accepted: %v", err)
	}
	if err = now.RequestRollback(t.Context(), "1.0.0"); err != nil {
		t.Fatal(err)
	}
	updated.done <- nil
	m, rolled := x.next(t, launches, "1.0.0")
	if err = m.ConfirmStart(); err != nil {
		t.Fatal(err)
	}
	checkStatus(t, m, "1.0.0", "1.1.0", "")
	if r, err = m.Check(t.Context()); err != nil || r != nil {
		t.Fatalf("rollback lowered automatic version floor: %v %v", r, err)
	}
	rolled.done <- nil
	if err = recv(t, done); err != nil {
		t.Fatal(err)
	}
	s, err := m.state()
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(m.versionDir(s.Current), "my-data.txt")
	writeFixture(t, foreign, "not installer-owned")
	changed := filepath.Join(m.versionDir(s.Previous), "node", "node.exe")
	writeFixture(t, changed, "user-replaced file")
	if err = Uninstall(x.root, x.pub, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{x.business, x.paths.PiModels, filepath.Join(x.paths.Source, ArchiveName), foreign, changed} {
		if _, e := os.Stat(p); e != nil {
			t.Fatal("卸载删除了用户文件", e)
		}
	}
	for _, p := range []string{filepath.Join(x.root, LauncherName), filepath.Join(x.root, InstallRecordName), filepath.Join(m.versionDir(s.Current), "node", "node.exe")} {
		if _, e := os.Stat(p); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("卸载留下安装文件", e)
		}
	}
}

func waitState(t *testing.T, m *Manager, want func(installState) bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		s, err := m.state()
		if err == nil && want(s) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("等待引导器提交状态超时")
}

func TestLaunchFailureRollback(t *testing.T) {
	for _, mode := range []string{"exit without readiness", "readiness timeout", "service exit timeout", "service exit error"} {
		t.Run(mode, func(t *testing.T) {
			x := newTestInstallation(t)
			x.publish(t, "1.1.0")
			l, d := x.run(t, startBudget)
			m, old := x.next(t, l, "1.0.0")
			queue(t, m, "1.1.0")
			if err := Uninstall(x.root, x.pub, nil); !errors.Is(err, ErrBusy) {
				t.Fatalf("uninstall running app: %v", err)
			}
			failure := "1.1.0"
			if strings.HasPrefix(mode, "service") {
				failure = ""
				if mode == "service exit timeout" {
					if err := m.mutate(func(s *installState) error { s.Pending.Deadline = time.Now().Add(-time.Second); return nil }); err != nil {
						t.Fatal(err)
					}
					waitState(t, m, func(s installState) bool { return s.Pending == nil && s.Running != nil && s.Running.Restart })
					checkStatus(t, m, "1.0.0", "", "")
					old.done <- nil
				} else {
					old.done <- errors.New("close failed")
				}
			} else {
				old.done <- nil
				candidate, child := x.next(t, l, "1.1.0")
				if mode == "readiness timeout" {
					if err := candidate.mutate(func(s *installState) error { s.Trial.Deadline = time.Now().Add(-time.Second); return nil }); err != nil {
						t.Fatal(err)
					}
					waitState(t, candidate, func(s installState) bool { return s.Trial == nil && s.Running != nil && s.Running.Reverted })
					checkStatus(t, candidate, "1.0.0", "", "1.1.0")
					if e := candidate.ConfirmStart(); !errors.Is(e, ErrStale) {
						t.Fatalf("late readiness accepted: %v", e)
					}
					select {
					case <-l:
						t.Fatal("previous version launched while candidate still active")
					default:
					}
				}
				child.done <- errors.New("candidate exits")
			}
			active, child := x.next(t, l, "1.0.0")
			checkStatus(t, active, "1.0.0", "", failure)
			child.done <- nil
			if err := recv(t, d); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestRejectTamperedLocalPackageAndInstalledTree(t *testing.T) {
	x := newTestInstallation(t)
	r := x.publish(t, "1.1.0")
	l, d := x.run(t, startBudget)
	m, old := x.next(t, l, "1.0.0")
	p := filepath.Join(x.paths.Source, ArchiveName)
	a, err := os.OpenFile(p, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.WriteAt([]byte{0}, 0); err != nil {
		t.Fatal(err)
	}
	a.Close()
	if _, err = m.Prepare(t.Context(), &r); !errors.Is(err, ErrArchive) {
		t.Fatalf("modified archive staged: %v", err)
	}
	x.publish(t, "1.1.0")
	prepared, err := m.Prepare(t.Context(), &r)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(m.versionDir(prepared.ref), "node", "unexpected.dll"), "foreign")
	if err = m.RequestSwitch(t.Context(), prepared); !errors.Is(err, ErrInstall) {
		t.Fatalf("tree with foreign file activated: %v", err)
	}
	if err = m.RequestSwitch(context.Background(), &Prepared{}); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	old.done <- nil
	if err = recv(t, d); err != nil {
		t.Fatal(err)
	}
}
