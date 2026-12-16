package ui

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestShellCommandUsesDirectoryCapturedAtInvocation(t *testing.T) {
	helper := shellTestHelper(t, "cwd")
	app, originalDir := createTestApp(t)
	otherDir := t.TempDir()
	_, cmd := app.runCommand("!" + helper)
	app.state.Cwd = otherDir
	result := cmd()
	message, ok := result.(ShellOutputMsg)
	if !ok {
		t.Fatalf("shell command returned %T; want ShellOutputMsg", result)
	}
	if message.Err != nil || strings.TrimSpace(message.Output) != filepath.Clean(originalDir) {
		t.Fatalf("shell ran in %q, error %v; want %q", strings.TrimSpace(message.Output), message.Err, filepath.Clean(originalDir))
	}
}

func TestInteractiveShellCommandRunsInCurrentDirectory(t *testing.T) {
	app, cwd := createTestApp(t)
	model, cmd := app.runCommand("shell")
	if model != app || cmd == nil {
		t.Fatalf(":shell returned model %T and command %v", model, cmd != nil)
	}
	if !strings.Contains(app.state.Message, cwd) {
		t.Fatalf(":shell startup message = %q, want current directory %q", app.state.Message, cwd)
	}
	if _, cmd := app.runCommand("shell unexpected"); cmd != nil || !strings.Contains(app.state.Message, "Usage: :shell") {
		t.Fatalf(":shell accepted arguments or returned command: message=%q command=%v", app.state.Message, cmd != nil)
	}
}

func TestInteractiveShellCompletionReportsReturnAndRefreshes(t *testing.T) {
	app, _ := createTestApp(t)
	_, cmd := app.Update(interactiveShellDoneMsg{})
	if cmd == nil || app.state.Message != "Returned from shell" {
		t.Fatalf("shell completion message=%q refresh=%v", app.state.Message, cmd != nil)
	}
	_, cmd = app.Update(interactiveShellDoneMsg{Err: errors.New("shell exited 7")})
	if cmd == nil || !strings.Contains(app.state.Message, "shell exited 7") {
		t.Fatalf("failed shell completion message=%q refresh=%v", app.state.Message, cmd != nil)
	}
}

func TestShutdownCancelsAndWaitsForRunningShellCommand(t *testing.T) {
	helper := shellTestHelper(t, "wait")
	app, _ := createTestApp(t)
	_, cmd := app.runCommand("!" + helper)
	var task shellCommandTask
	for _, task = range app.shellCommands {
		break
	}
	if task.done == nil {
		t.Fatal("shell command did not register its cleanup handle")
	}
	go func() { _ = cmd() }()
	shutdownDone := make(chan struct{})
	go func() {
		app.Shutdown()
		close(shutdownDone)
	}()
	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown blocked on a running shell command")
	}
	select {
	case <-task.done:
	default:
		t.Fatal("Shutdown returned before shell process cleanup finished")
	}
}

func TestShellCommandOutputIsBounded(t *testing.T) {
	helper := shellTestHelper(t, "large-output")
	app, _ := createTestApp(t)
	_, cmd := app.runCommand("!" + helper)
	result := cmd()
	message, ok := result.(ShellOutputMsg)
	if !ok {
		t.Fatalf("shell command returned %T; want ShellOutputMsg", result)
	}
	if !errors.Is(message.Err, errExternalOutputLimit) {
		t.Fatalf("shell output error = %v; want output limit", message.Err)
	}
	if len(message.Output) != maxExternalStdout {
		t.Fatalf("captured %d bytes; want bounded at %d", len(message.Output), maxExternalStdout)
	}
}
