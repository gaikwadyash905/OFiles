//go:build darwin

package ui

import "os/exec"

func newExternalOpenCommand(path string) *exec.Cmd {
	return exec.Command("open", path)
}
