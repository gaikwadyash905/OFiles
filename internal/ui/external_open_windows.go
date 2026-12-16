//go:build windows

package ui

import "os/exec"

func newExternalOpenCommand(path string) *exec.Cmd {
	return exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", path)
}
