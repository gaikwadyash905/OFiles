package ui

import (
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestShellCommandUsesPlatformShell(t *testing.T) {
	t.Setenv("SHELL", "")
	t.Setenv("COMSPEC", "test-cmd.exe")
	command := newShellCommand("echo hello")
	if runtime.GOOS == "windows" {
		if command.Path != "test-cmd.exe" || !reflect.DeepEqual(command.Args, []string{"test-cmd.exe", "/C", "echo hello"}) {
			t.Fatalf("Windows command = path %q args %#v", command.Path, command.Args)
		}
		return
	}
	if filepath.Base(command.Path) != "sh" || !reflect.DeepEqual(command.Args, []string{"sh", "-c", "echo hello"}) {
		t.Fatalf("Unix command = path %q args %#v", command.Path, command.Args)
	}
}

func TestInteractiveShellUsesConfiguredShellWithoutCommandArguments(t *testing.T) {
	t.Setenv("SHELL", "interactive-test-shell")
	command := newInteractiveShell()
	want := []string{"interactive-test-shell"}
	if runtime.GOOS != "windows" {
		want = append(want, "-i")
	}
	if command.Path != "interactive-test-shell" || !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("interactive shell = path %q args %#v", command.Path, command.Args)
	}
}

func TestWindowsShellHonorsSHELLOverride(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows shell selection")
	}
	t.Setenv("SHELL", `C:\Program Files\Git\bin\bash.exe`)
	command := newShellCommand("echo hello")
	want := []string{`C:\Program Files\Git\bin\bash.exe`, "-c", "echo hello"}
	if command.Path != want[0] || !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("SHELL override command = path %q args %#v", command.Path, command.Args)
	}
}
