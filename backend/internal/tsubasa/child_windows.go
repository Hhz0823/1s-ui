package tsubasa

import (
	"os/exec"
	"syscall"
)

func configureChild(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
