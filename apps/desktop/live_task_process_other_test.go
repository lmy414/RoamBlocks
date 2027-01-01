//go:build !windows

package main

import "os/exec"

func hideTask255Process(*exec.Cmd) {}
