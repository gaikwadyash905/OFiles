//go:build aix || darwin || dragonfly || freebsd || illumos || linux || netbsd || openbsd || solaris

package ui

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

// configureCommandCancellation keeps configured shell commands and their
// descendants in one process group so canceling a preview or timing out a hook
// cannot leave child processes running in the background.
func configureCommandCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second // Bound pipe waits if a child escaped cancellation.
}
