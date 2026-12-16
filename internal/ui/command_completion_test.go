package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestCommandCompletionHandlesQuotedAndEscapedSpaces(t *testing.T) {
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, "project docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`:cd "project d`, `:cd project\ d`} {
		completed := autocompleteCommandText(input, cwd)
		args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
		if err != nil {
			t.Fatalf("parse completed command %q: %v", completed, err)
		}
		if !reflect.DeepEqual(args, []string{"cd", "project docs" + string(filepath.Separator)}) {
			t.Errorf("completion %q -> %q -> %#v", input, completed, args)
		}
	}
}

func TestShellCommandCompletionIncludesExecutablePathEntries(t *testing.T) {
	bin := t.TempDir()
	secondBin := t.TempDir()
	t.Setenv("PATH", strings.Join([]string{bin, secondBin}, string(os.PathListSeparator)))
	t.Setenv("PATHEXT", ".EXE;.CMD")
	for name, mode := range map[string]os.FileMode{
		"git.EXE":       0o755,
		"git-z.EXE":     0o755,
		"git-notes":     0o644,
		"git-tools.EXE": os.ModeDir | 0o755,
	} {
		path := filepath.Join(bin, name)
		if mode.IsDir() {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, []byte("test"), mode.Perm()); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(secondBin, "git-a.EXE"), []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := autocompleteCommandText(":!git.", t.TempDir()); got != ":!git.EXE" {
		t.Fatalf("shell command completion = %q, want :!git.EXE", got)
	}
	if got := autocompleteCommandText(":!git-", t.TempDir()); got != ":!git-z.EXE" {
		t.Fatalf("shell completion ignored PATH precedence: got %q, want first-directory result :!git-z.EXE", got)
	}
	if got := autocompleteCommandText(":!git-n", t.TempDir()); got != ":!git-n" {
		t.Fatalf("non-executable PATH entry completed as %q", got)
	}
}

func TestOpenWithCompletionFindsProgramsOnPath(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	name := "viewer"
	if runtime.GOOS == "windows" {
		name += ".EXE"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte("test"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, name+"-notes"), []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	if got, want := autocompleteCommandText(":open-with vie", cwd), ":open-with "+name; got != want {
		t.Fatalf("open-with completion = %q, want %q", got, want)
	}
	if got, want := autocompleteCommandText(":open-with "+name, cwd), ":open-with "+name+" "; got != want {
		t.Fatalf("exact open-with completion = %q, want %q", got, want)
	}
	if got := autocompleteCommandText(":open-with ", cwd); got != ":open-with " {
		t.Fatalf("empty open-with program completion = %q; should wait for a prefix", got)
	}
	if got := autocompleteCommandText(":open-with viewer-n", cwd); got != ":open-with viewer-n" {
		t.Fatalf("non-executable PATH entry completed as %q", got)
	}
}

func TestShellCommandCompletionQuotesMetacharacterNames(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell quoting is not used on Windows")
	}
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Skipf("POSIX shell is unavailable: %v", err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	name := "git;printf"
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := autocompleteCommandText(":!git;", t.TempDir()); got != ":!'git;printf'" {
		t.Fatalf("shell metacharacter completion = %q, want a quoted command token", got)
	}

	// Validate the output with an actual POSIX shell parser. A textual
	// assertion alone would miss quoting that looks plausible but still lets
	// punctuation become shell syntax.
	completed := strings.TrimPrefix(autocompleteCommandText(":!git;", t.TempDir()), ":!")
	output, err := exec.Command(shell, "-c", "printf '%s' "+completed).Output()
	if err != nil {
		t.Fatalf("shell rejected completed token %q: %v", completed, err)
	}
	if got := string(output); got != name {
		t.Fatalf("shell parsed completed token as %q, want %q", got, name)
	}
}

func TestShellCompletionTokenEscapesOrRejectsUnsafeNames(t *testing.T) {
	cases := []struct {
		name string
		goos string
		want string
		ok   bool
	}{
		{name: "git", goos: "linux", want: "git", ok: true},
		{name: "my tool", goos: "linux", want: "'my tool'", ok: true},
		{name: "git;touch", goos: "linux", want: "'git;touch'", ok: true},
		{name: "git'log", goos: "linux", want: "'git'\\''log'", ok: true},
		{name: "工具", goos: "linux", want: "'工具'", ok: true},
		{name: "git\nlog", goos: "linux", ok: false},
		{name: "git.EXE", goos: "windows", want: "git.EXE", ok: true},
		{name: "git&shutdown.EXE", goos: "windows", ok: false},
		{name: "my tool.EXE", goos: "windows", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.goos, func(t *testing.T) {
			got, ok := shellCompletionToken(tc.name, tc.goos)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("shellCompletionToken(%q, %q) = %q, %v; want %q, %v", tc.name, tc.goos, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestExecutableForCompletionUsesUnixModeAndWindowsPathExt(t *testing.T) {
	cases := []struct {
		name    string
		mode    os.FileMode
		goos    string
		pathExt string
		want    bool
	}{
		{name: "script", mode: 0o755, goos: "linux", want: true},
		{name: "document", mode: 0o644, goos: "linux", want: false},
		{name: "git.EXE", mode: 0o644, goos: "windows", pathExt: ".exe;.cmd", want: true},
		{name: "build.CMD", mode: 0o644, goos: "windows", pathExt: ".EXE;.CMD", want: true},
		{name: "notes.txt", mode: 0o755, goos: "windows", pathExt: ".EXE;.CMD", want: false},
		{name: "git.exe", mode: os.ModeDir | 0o755, goos: "windows", pathExt: ".EXE", want: false},
		{name: "tool.COM", mode: 0o644, goos: "windows", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/"+tc.goos, func(t *testing.T) {
			if got := executableForCompletion(tc.mode, tc.name, tc.goos, tc.pathExt); got != tc.want {
				t.Fatalf("executableForCompletion(%#o, %q, %q, %q) = %v, want %v", tc.mode, tc.name, tc.goos, tc.pathExt, got, tc.want)
			}
		})
	}
}

func TestCommandNameCompletionUsesRegistryAliasesAndCustomAliases(t *testing.T) {
	for input, want := range map[string]string{
		":reload-c": ":reload-config ",
		":refresh":  ":refresh ",
		":git-fi":   ":git-files ",
		":q":        ":q ",
		":ofi":      ":ofiles-d",
		":unknown":  ":unknown",
	} {
		got := autocompleteCommandTextWithAliases(input, t.TempDir(), map[string]string{
			"ofiles-dev":    "developer",
			"ofiles-doctor": "help",
		})
		if got != want {
			t.Errorf("autocompleteCommandTextWithAliases(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestProfileArgumentCompletionUsesInstalledNames(t *testing.T) {
	for input, want := range map[string]string{
		":profile comp":     ":profile compact ",
		":profile dev":      ":profile developer ",
		":profile lig":      ":profile light ",
		":profile plain":    ":profile plain ",
		":profile unknown":  "",
		":profile compact ": ":profile compact ",
		":profile ":         ":profile ",
	} {
		got := autocompleteLuaProfileArgument(input, []string{"compact", "developer", "light", "plain"})
		if got != want {
			t.Errorf("autocompleteLuaProfileArgument(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestThemeArgumentCompletionUsesInstalledNames(t *testing.T) {
	for input, want := range map[string]string{
		":theme tok":          ":theme tokyo-night ",
		":theme cat":          ":theme catppuccin-mocha ",
		":theme unknown":      "",
		":theme tokyo-night ": ":theme tokyo-night ",
	} {
		got := autocompleteLuaThemeArgument(input, []string{"catppuccin-mocha", "tokyo-night"})
		if got != want {
			t.Errorf("autocompleteLuaThemeArgument(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCommandModeTabCompletesRegisteredCommand(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Mode = models.ModeCommand
	app.state.Command = ":reload-c"
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyTab})
	app = model.(*App)
	if cmd == nil {
		t.Fatal("Tab did not start command completion")
	}
	model, _ = app.Update(cmd())
	app = model.(*App)
	if app.state.Command != ":reload-config " {
		t.Fatalf("Tab completed command to %q, want %q", app.state.Command, ":reload-config ")
	}
}

func TestCommandModeTabCompletesInstalledLuaProfile(t *testing.T) {
	dir := t.TempDir()
	profiles := filepath.Join(dir, "profiles")
	if err := os.MkdirAll(profiles, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profiles, "compact.lua"), []byte(`return {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := newAppModel(t.TempDir(), AppOptions{ConfigPath: configPath, UseConfig: true})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Shutdown()
	app.state.Mode = models.ModeCommand
	app.state.Command = ":profile comp"
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyTab})
	app = model.(*App)
	if cmd == nil {
		t.Fatal("Tab did not start profile completion")
	}
	model, _ = app.Update(cmd())
	app = model.(*App)
	if app.state.Command != ":profile compact " {
		t.Fatalf("profile completion = %q, want %q", app.state.Command, ":profile compact ")
	}
}

func TestCommandModeTabCompletesLuaAlias(t *testing.T) {
	app, _ := createTestApp(t)
	app.commandAliases = map[string]string{"project-status": "gs"}
	app.state.Mode = models.ModeCommand
	app.state.Command = ":project-s"
	model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyTab})
	app = model.(*App)
	if cmd == nil {
		t.Fatal("Tab did not start alias completion")
	}
	model, _ = app.Update(cmd())
	app = model.(*App)
	if app.state.Command != ":project-status " {
		t.Fatalf("Tab completed alias to %q, want %q", app.state.Command, ":project-status ")
	}
}

func TestCommandModeTabExplainsAmbiguousAndUnknownPrefixes(t *testing.T) {
	for _, tc := range []struct {
		command string
		message string
	}{
		{command: ":g", message: "Commands:"},
		{command: ":no-such-command", message: "No command matches no-such-command"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			app, _ := createTestApp(t)
			app.state.Mode = models.ModeCommand
			app.state.Command = tc.command
			model, cmd := app.Update(tea.KeyMsg{Type: tea.KeyTab})
			app = model.(*App)
			if cmd == nil {
				t.Fatal("Tab did not start command completion")
			}
			model, _ = app.Update(cmd())
			app = model.(*App)
			if app.state.Message != tc.message && !strings.HasPrefix(app.state.Message, tc.message) {
				t.Fatalf("Tab feedback = %q, want prefix %q", app.state.Message, tc.message)
			}
			app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
			if app.state.Message != "" {
				t.Fatalf("editing command kept stale completion feedback %q", app.state.Message)
			}
		})
	}
}

func TestPathCompletionHidesDotfilesUntilRequested(t *testing.T) {
	cwd := t.TempDir()
	for _, name := range []string{".hidden-dir", "visible-dir"} {
		if err := os.Mkdir(filepath.Join(cwd, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for input, name := range map[string]string{":cd ": "visible-dir", ":cd .hid": ".hidden-dir"} {
		completed := autocompleteCommandText(input, cwd)
		args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
		if err != nil || !reflect.DeepEqual(args, []string{"cd", name + string(filepath.Separator)}) {
			t.Fatalf("directory completion %q did not produce the intended argument: %q, %v", completed, args, err)
		}
	}
}

func TestPathCompletionPreservesTildeHomeShortcut(t *testing.T) {
	completed := autocompleteCommandText(":cd ~", t.TempDir())
	args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
	if err != nil || !reflect.DeepEqual(args, []string{"cd", "~" + string(filepath.Separator)}) {
		t.Fatalf("home completion %q did not preserve the shortcut: %q, %v", completed, args, err)
	}
}

func TestPathCompletionCanContinueInsideEscapedDirectory(t *testing.T) {
	cwd := t.TempDir()
	nested := filepath.Join("project docs", "it's notes")
	if err := os.MkdirAll(filepath.Join(cwd, nested), 0o755); err != nil {
		t.Fatal(err)
	}
	parent := autocompleteCommandText(":cd proj", cwd)
	completed := autocompleteCommandText(parent+"it", cwd)
	args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
	if err != nil || !reflect.DeepEqual(args, []string{"cd", nested + string(filepath.Separator)}) {
		t.Fatalf("repeated completion corrupted the full path: parent=%q completed=%q args=%q err=%v", parent, completed, args, err)
	}
	if info, err := os.Stat(filepath.Join(cwd, args[1])); err != nil || !info.IsDir() {
		t.Fatalf("completed argument does not resolve to the nested directory: %v", err)
	}
}

func TestPathCompletionContinuesInsideForwardSlashPath(t *testing.T) {
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "project docs", "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	completed := autocompleteCommandText(`:cd "project docs/no`, cwd)
	args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
	if err != nil || !reflect.DeepEqual(args, []string{"cd", "project docs/notes/"}) {
		t.Fatalf("forward-slash path completion lost its parent or changed separators: %q -> %q, %v", completed, args, err)
	}
}

func TestPathCompletionCanContinueAfterHomeShortcut(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.Mkdir(filepath.Join(home, "project docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	parent := autocompleteCommandText(":cd ~", t.TempDir())
	completed := autocompleteCommandText(parent+"pro", t.TempDir())
	args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
	want := "~" + string(filepath.Separator) + "project docs" + string(filepath.Separator)
	if err != nil || !reflect.DeepEqual(args, []string{"cd", want}) {
		t.Fatalf("home-directory completion lost the shortcut or path: %q -> %q, %v", completed, args, err)
	}
}

func TestRenameCompletionDoesNotReplaceNewNameWithExistingPath(t *testing.T) {
	cwd := t.TempDir()
	for _, name := range []string{"old-name", "new-name-that-exists"} {
		if err := os.WriteFile(filepath.Join(cwd, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	input := ":rename old-name new-name"
	if got := autocompleteCommandText(input, cwd); got != input {
		t.Fatalf("rename target completion = %q, want unchanged %q", got, input)
	}
}

func TestRegexRenameCompletionLeavesPatternAndReplacementUnchanged(t *testing.T) {
	input := `:rename-regex '^IMG_' 'photo-'`
	if got := autocompleteCommandText(input, t.TempDir()); got != input {
		t.Fatalf("regex rename completion changed its arguments: %q", got)
	}
}

func TestSetCommandCompletesOnlySupportedOptions(t *testing.T) {
	for input, want := range map[string]string{
		":set ":         ":set hidden ",
		":set siz":      ":set sizes ",
		":set nosiz":    ":set nosizes ",
		":set previewt": ":set previewtext ",
		":set noprev":   ":set nopreviewtext ",
		":set sor":      ":set sort=name ",
		":set sort=":    ":set sort=name ",
		":set sort=ti":  ":set sort=time ",
		":set nope":     ":set nope",
	} {
		if got := autocompleteCommandText(input, t.TempDir()); got != want {
			t.Errorf("autocompleteCommandText(%q) = %q, want %q", input, got, want)
		}
	}
}
