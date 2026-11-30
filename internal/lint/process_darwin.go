//go:build darwin

package lint

import (
	"os"
	"os/exec"
	"syscall"
)

func configureProcess(cmd *exec.Cmd) {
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
}

func cleanupProcess(cmd *exec.Cmd) (bool, error) {
	if cmd.Process == nil {
		return false, nil
	}
	group := -cmd.Process.Pid
	err := syscall.Kill(group, 0)
	if err == syscall.ESRCH {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	if err := syscall.Kill(group, syscall.SIGKILL); err != nil && err != syscall.ESRCH {
		return true, err
	}
	return true, nil
}
