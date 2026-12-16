package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gaikwadyash905/OFiles/internal/config"
)

func TestExternalOpenCommandPreservesPathArgument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file with spaces.txt")
	command := newExternalOpenCommand(path)
	if len(command.Args) == 0 || command.Args[len(command.Args)-1] != path {
		t.Fatalf("opener args = %#v, path argument = %q", command.Args, path)
	}
	want := "xdg-open"
	switch runtime.GOOS {
	case "darwin":
		want = "open"
	case "windows":
		want = "rundll32.exe"
	}
	if filepath.Base(command.Path) != want {
		t.Fatalf("opener executable = %q, want %q", command.Path, want)
	}
}

func TestConfiguredEditorCommandPrefersVisualAndPreservesArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file with spaces.txt")
	command, configured, err := configuredEditorCommand(`nvim --cmd 'set nowrap'`, "nano --readonly", path)
	if err != nil || !configured {
		t.Fatalf("configured=%v err=%v", configured, err)
	}
	want := []string{"nvim", "--cmd", "set nowrap", path}
	if !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("command args = %#v, want %#v", command.Args, want)
	}
}

func TestConfiguredEditorCommandUsesEditorFallbackAndCanBeUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	command, configured, err := configuredEditorCommand("  ", "nvim --wait", path)
	if err != nil || !configured || !reflect.DeepEqual(command.Args, []string{"nvim", "--wait", path}) {
		t.Fatalf("fallback command=%v configured=%v err=%v", command, configured, err)
	}
	command, configured, err = configuredEditorCommand("", "\t", path)
	if err != nil || configured || command != nil {
		t.Fatalf("unset editor command=%v configured=%v err=%v", command, configured, err)
	}
}

func TestExternalFileOpenCommandUsesConfiguredEditorForExplicitPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file with spaces.txt")
	command, configured, err := externalFileOpenCommand(`nvim --cmd 'set nowrap'`, "nano", path)
	if err != nil || !configured {
		t.Fatalf("configured=%v err=%v", configured, err)
	}
	want := []string{"nvim", "--cmd", "set nowrap", path}
	if !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("explicit-path editor args = %#v, want %#v", command.Args, want)
	}
}

func TestExternalFileOpenCommandFallsBackToPlatformOpener(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file with spaces.txt")
	command, configured, err := externalFileOpenCommand("", "", path)
	if err != nil || configured {
		t.Fatalf("configured=%v err=%v", configured, err)
	}
	if len(command.Args) == 0 || command.Args[len(command.Args)-1] != path {
		t.Fatalf("platform opener args = %#v, want path %q as one argument", command.Args, path)
	}
}

func TestConfiguredOpenersMatchExtensionsAndPassPathAsOneArgument(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive with spaces;$(no-shell).tar.gz")
	openers := []config.OpenerConfig{{
		Extensions: []string{"pdf", "tar.gz"},
		Command:    "archive-viewer",
		Args:       []string{"--open", "{file}", "{name}", "{dir}"},
	}}
	command, configured, err := externalFileOpenCommandWithOpeners("", "", path, openers)
	if err != nil || !configured {
		t.Fatalf("configured=%v err=%v", configured, err)
	}
	want := []string{"archive-viewer", "--open", path, filepath.Base(path), filepath.Dir(path)}
	if !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("configured opener args = %#v, want %#v", command.Args, want)
	}
}

func TestConfiguredOpenerExecutesPathWithoutShellExpansion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file with spaces;$(touch pwned).txt")
	capture := filepath.Join(t.TempDir(), "argv.json")
	t.Setenv("OFILES_TEST_OPENER_HELPER", "1")
	t.Setenv("OFILES_TEST_OPENER_CAPTURE", capture)
	command, matched := configuredOpenerCommand([]config.OpenerConfig{{
		Extensions: []string{"txt"},
		Command:    os.Args[0],
		Args:       []string{"-test.run=^TestConfiguredOpenerHelperProcess$"},
	}}, path)
	if !matched {
		t.Fatal("configured opener did not match .txt file")
	}
	command.Dir = filepath.Dir(path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("run configured opener: %v; output=%s", err, output)
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(data, &args); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, []string{"-test.run=^TestConfiguredOpenerHelperProcess$", path}) {
		t.Fatalf("child argv = %#v; want exact path as one argument", args)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "pwned")); !os.IsNotExist(err) {
		t.Fatalf("shell metacharacters created a file: stat error=%v", err)
	}
}

func TestConfiguredOpenerHelperProcess(t *testing.T) {
	if os.Getenv("OFILES_TEST_OPENER_HELPER") != "1" {
		return
	}
	capture := os.Getenv("OFILES_TEST_OPENER_CAPTURE")
	if capture == "" {
		return
	}
	data, err := json.Marshal(os.Args[1:])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(capture, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestConfiguredOpenerAppendsPathAndOverridesGenericEditor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	openers := []config.OpenerConfig{{Extensions: []string{"md"}, Command: "markdown-app"}}
	command, configured, err := externalFileOpenCommandWithOpeners("", "", path, openers)
	if err != nil || !configured || !reflect.DeepEqual(command.Args, []string{"markdown-app", path}) {
		t.Fatalf("opener command=%v configured=%v err=%v", command, configured, err)
	}
	command, configured, err = externalFileOpenCommandWithOpeners("nvim", "", path, openers)
	if err != nil || !configured || !reflect.DeepEqual(command.Args, []string{"markdown-app", path}) {
		t.Fatalf("matching file opener should override generic editor: command=%v configured=%v err=%v", command, configured, err)
	}
}

func TestDirectFileOpenCommandAppendsPathWithoutChangingArgumentBoundaries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes with spaces;$(no-shell).md")
	command, err := directFileOpenCommand([]string{"nvim", "--clean", "--cmd", "set nowrap"}, path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"nvim", "--clean", "--cmd", "set nowrap", path}
	if !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("open-with args = %#v, want %#v", command.Args, want)
	}
}

func TestRuntimeConfigMakesLuaOpenersAvailableToFileOpening(t *testing.T) {
	app, _ := createTestApp(t)
	cfg := config.Default()
	cfg.Openers = []config.OpenerConfig{{Extensions: []string{"pdf"}, Command: "pdf-viewer"}}
	app.applyRuntimeConfig(cfg)

	path := filepath.Join(t.TempDir(), "manual.pdf")
	command, configured, err := app.externalOpenCommand(path)
	if err != nil || !configured || !reflect.DeepEqual(command.Args, []string{"pdf-viewer", path}) {
		t.Fatalf("runtime opener command=%v configured=%v err=%v", command, configured, err)
	}
}

func TestEditWithExplicitPathHonorsConfiguredEditor(t *testing.T) {
	t.Setenv("VISUAL", `nvim "unterminated`)
	app, _ := createTestApp(t)
	_, command := app.runCommand(`edit "file with spaces.txt"`)
	if command != nil {
		t.Fatal(":edit with an invalid VISUAL command unexpectedly launched the platform opener")
	}
	if !strings.Contains(app.state.Message, "Invalid editor command") {
		t.Fatalf(":edit did not report the configured editor error: %q", app.state.Message)
	}
}
