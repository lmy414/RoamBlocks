package desktopupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func (m *Manager) mutate(fn func(*installState) error) error {
	// A Prepare can hold the write lock for a large archive. Do not drop state
	// transitions while the exiting client still has a competing UI operation.
	deadline := time.Now().Add(15 * time.Second)
	for {
		unlock, err := m.mutation()
		if errors.Is(err, ErrBusy) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		if err != nil {
			return err
		}
		defer unlock()
		s, err := m.state()
		if err != nil {
			return err
		}
		if err = fn(&s); err != nil {
			return err
		}
		return m.save(s)
	}
}

func revert(s *installState) {
	s.Failed = s.Current.Version
	s.Current, s.Previous = s.Previous, s.Trial.RestorePrevious
	s.Trial = nil
	s.Pending = nil
	s.Running.Reverted = true
}

func startID() (string, error) {
	var id [32]byte
	_, err := rand.Read(id[:])
	return hex.EncodeToString(id[:]), err
}

type childProcess interface {
	PID() int
	Wait() error
}
type commandProcess struct{ *exec.Cmd }

func (p commandProcess) PID() int { return p.Process.Pid }

type startChild func(vdir string, env []string) (childProcess, error)

// Launch waits for the managed Node launcher. It never kills a process, even
// on a failed version: rollback changes the next run, not a live data writer.
func Launch(root string, key ed25519.PublicKey) error {
	m, err := readManager(root, "", key)
	if err != nil {
		return err
	}
	return m.launch(startNode, startBudget)
}

func startNode(dir string, env []string) (childProcess, error) {
	cmd := exec.Command(filepath.Join(dir, "node", "node.exe"), filepath.Join(dir, "scripts", "mio-desktop-launcher.mjs"))
	cmd.Dir = dir
	cmd.Env = env
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return commandProcess{cmd}, nil
}

func (m *Manager) env(id string) []string {
	env := make([]string, 0, len(os.Environ())+7)
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		// Installed launch must not attach to a dev service or get code/paths from
		// Node environment overrides. Service resolves business data independently.
		k = strings.ToUpper(k)
		if strings.HasPrefix(k, "MIO_") || k == "NODE_OPTIONS" || k == "NODE_PATH" || k == "NODE_COMPILE_CACHE" {
			continue
		}
		env = append(env, item)
	}
	data := filepath.Join(filepath.Dir(filepath.Dir(m.root)), "Mio")
	// Match the ordinary Pi-managed launcher. The trial service-data archive
	// may contain queued messages and must never be reopened by live Pi.
	return append(env, InstallRootEnv+"="+m.root, StartIDEnv+"="+id,
		"MIO_DATA_DIR="+filepath.Join(data, "service-pi-v1"), "MIO_CLIENT_DIR="+filepath.Join(data, "client"),
		"MIO_PI_ROOT="+m.rec.Paths.PiRoot, "MIO_PI_MODELS="+m.rec.Paths.PiModels)
}

func (m *Manager) launch(start startChild, budget time.Duration) error {
	releaseRun, err := tryLock(filepath.Join(m.root, runLock))
	if err != nil {
		return err
	}
	defer releaseRun()
	if err = m.mutate(func(s *installState) error {
		if s.Uninstalling || s.Running != nil && processAlive(s.Running.PID) {
			return ErrBusy
		}
		if s.Trial != nil {
			revert(s)
		}
		// A crashed supervisor never counts as a normal service shutdown.
		s.Running, s.Pending = nil, nil
		return nil
	}); err != nil {
		return err
	}
	for nextTrial := false; ; {
		id, err := startID()
		if err != nil {
			return err
		}
		var proc childProcess
		var launchErr error
		if err = m.mutate(func(s *installState) error {
			if err := m.verifyVersion(context.Background(), s.Current); err != nil {
				launchErr = err
			} else {
				proc, launchErr = start(m.versionDir(s.Current), m.env(id))
			}
			if launchErr != nil {
				if nextTrial {
					revert(s)
					s.Running = nil
				}
				return nil
			}
			s.Running = &runInfo{ID: id, PID: proc.PID(), Started: time.Now()}
			if nextTrial {
				s.Trial.ID = id
				s.Trial.Deadline = time.Now().Add(budget)
			}
			return nil
		}); err != nil {
			// Keep the run lock until any process already started has exited.
			if proc != nil {
				_ = proc.Wait()
			}
			return err
		}
		if launchErr != nil {
			if nextTrial {
				nextTrial = false
				continue
			}
			return launchErr
		}
		done := make(chan error, 1)
		go func() { done <- proc.Wait() }()
		tick := time.NewTicker(200 * time.Millisecond)
		var childErr, errorDuringRun error
	waiting:
		for {
			select {
			case childErr = <-done:
				break waiting
			case <-tick.C:
				s, err := m.state()
				if err != nil {
					continue
				}
				now := time.Now()
				expiredTrial := s.Trial != nil && now.After(s.Trial.Deadline)
				expiredExit := s.Pending != nil && now.After(s.Pending.Deadline)
				if !expiredTrial && !expiredExit {
					continue
				}
				err = m.mutate(func(s *installState) error {
					if s.Trial != nil && time.Now().After(s.Trial.Deadline) {
						revert(s)
					}
					if s.Pending != nil && time.Now().After(s.Pending.Deadline) {
						s.Pending = nil
						s.Running.Restart = true
					}
					return nil
				})
				if err != nil {
					errorDuringRun = err
				}
			}
		}
		tick.Stop()
		restart := false
		nextTrial = false
		if err = m.mutate(func(s *installState) error {
			if s.Running == nil || s.Running.ID != id {
				return ErrStale
			}
			if s.Trial != nil {
				revert(s)
			}
			restart = s.Running.Reverted || s.Running.Restart
			p := s.Pending
			s.Running, s.Pending = nil, nil
			if !restart && childErr == nil && p != nil && time.Now().Before(p.Deadline) {
				eligible := p.Rollback && p.To == s.Previous || !p.Rollback && newer(p.To.Version, s.Floor) && p.To.Version != s.Failed
				if eligible && m.verifyVersion(context.Background(), p.To) == nil {
					restorePrevious := s.Previous
					if restorePrevious == p.To {
						restorePrevious = versionRef{}
					}
					s.Current, s.Previous = p.To, s.Current
					// Persist a trial marker before releasing the state lock. If the
					// supervisor stops before starting it, the next boot restores old.
					s.Running = &runInfo{ID: id, PID: proc.PID(), Started: time.Now()}
					s.Trial = &trial{restorePrevious, id, time.Now().Add(budget)}
					restart, nextTrial = true, true
				} else {
					restart = true
				}
			} else if !restart && p != nil {
				restart = true
			}
			return nil
		}); err != nil {
			return err
		}
		if !restart {
			return errors.Join(childErr, errorDuringRun)
		}
	}
}
