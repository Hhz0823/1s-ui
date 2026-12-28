//go:build !windows

package tsubasa

import "os/exec"

func configureChild(*exec.Cmd) {}
