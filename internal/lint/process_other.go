//go:build !darwin

package lint

import "os/exec"

func configureProcess(*exec.Cmd) {}

func cleanupProcess(*exec.Cmd) (bool, error) { return false, nil }
