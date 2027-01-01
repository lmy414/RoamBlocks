//go:build !windows || !amd64

package main

import (
	"crypto/ed25519"
	"fmt"
	"os"

	"github.com/lmy414/RoamBlocks/apps/desktop/internal/desktopupdate"
)

func runtimeCommand([]string, ed25519.PublicKey) error { return desktopupdate.ErrNotInstalled }
func showError(err error)                              { fmt.Fprintln(os.Stderr, err) }
func publishOutput(from, to string) error              { return os.Link(from, to) }
