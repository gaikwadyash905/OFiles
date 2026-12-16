//go:build !windows

package ui

import (
	"context"
	"os"
	"os/exec"
)

func newInteractiveShell() *exec.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "sh"
	}
	return exec.Command(shell, "-i")
}

func newShellCommand(command string) *exec.Cmd {
	return exec.Command("sh", "-c", command)
}

func newShellCommandContext(ctx context.Context, command string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", command)
}
