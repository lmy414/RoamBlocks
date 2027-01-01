//go:build !windows || !amd64

package desktopupdate

import (
	"os"
	"os/exec"
)

func hideConsole(*exec.Cmd) {}

func localPath(string) bool            { return false }
func reparse(string) (bool, error)     { return false, ErrNotInstalled }
func tryLock(string) (func(), error)   { return nil, ErrNotInstalled }
func replaceFile(string, string) error { return ErrNotInstalled }
func processAlive(int) bool            { return false }
func DefaultRoot() (string, error)     { return "", ErrNotInstalled }

func openSharedRead(p string) (*os.File, error) { return os.Open(p) }
