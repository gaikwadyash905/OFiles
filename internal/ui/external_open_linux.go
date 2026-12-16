//go:build linux

package ui

import "os/exec"

func newExternalOpenCommand(path string) *exec.Cmd {
	return exec.Command("xdg-open", path)
}
