//go:build windows

package ui

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

func shellCommandParts(command string) (string, []string) {
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell, []string{"-c", command}
	}
	shell := os.Getenv("COMSPEC")
	if shell == "" {
		shell = "cmd.exe"
	}
	return shell, []string{"/C", command}
}

func newShellCommand(command string) *exec.Cmd {
	shell, args := shellCommandParts(command)
	cmd := exec.Command(shell, args...)
	configureShellCommandLine(cmd, shell, command)
	return cmd
}

// cmd.exe parses its command tail differently from CommandLineToArgvW. Go's
// default argv encoding inserts backslashes before embedded quotes, which cmd
// passes on literally. /S removes only our outer pair of quotes.
func configureShellCommandLine(cmd *exec.Cmd, shell, command string) {
	if os.Getenv("SHELL") == "" {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(shell) + ` /D /S /C "` + command + `"`}
	}
}

func newInteractiveShell() *exec.Cmd {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = os.Getenv("COMSPEC")
	}
	if shell == "" {
		shell = "cmd.exe"
	}
	return exec.Command(shell)
}

func newShellCommandContext(ctx context.Context, command string) *exec.Cmd {
	shell, args := shellCommandParts(command)
	cmd := exec.CommandContext(ctx, shell, args...)
	configureShellCommandLine(cmd, shell, command)
	return cmd
}
