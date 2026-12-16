package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestBrowsingStatePreservesUserConfigAndLuaWinsViewSettings(t *testing.T) {
	app, dir := createTestApp(t)
	root := t.TempDir()
	app.configPath, app.configWritable = filepath.Join(root, "config.json"), true
	legacy := []byte(`{"show_hidden":false,"first_run_done":true}`)
	lua := []byte(`return { show_hidden = false, favourites = {"/starter-only"} }`)
	for path, data := range map[string][]byte{app.configPath: legacy, filepath.Join(root, "init.lua"): lua} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	app.state.ShowHidden, app.state.SortMode = true, "ext"
	app.state.Favourites = []string{dir}
	if err := app.saveRuntimeConfig(); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{app.configPath: legacy, filepath.Join(root, "init.lua"): lua} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(want) {
			t.Fatalf("user config changed: %s = %q, %v", path, got, err)
		}
	}
	cfg, err := config.LoadOrDefault(app.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ShowHidden || cfg.SortMode != "ext" || len(cfg.Favourites) != 1 || cfg.Favourites[0] != dir {
		t.Fatalf("precedence or pin persistence failed: %+v", cfg)
	}
	app.state.Favourites = []string{}
	if err := app.saveFavourites(); err != nil {
		t.Fatal(err)
	}
	cfg, err = config.LoadOrDefault(app.configPath)
	if err != nil || len(cfg.Favourites) != 0 || cfg.SortMode != "ext" {
		t.Fatalf("unpin changed view preferences or revived starter pins: %+v, %v", cfg, err)
	}
}

func TestPinAndDirectJumpUseExistingFavouritesAndHistory(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Favourites = nil
	app.runCommand(":pin")
	app.runCommand(":pin")
	if len(app.state.Favourites) != 1 {
		t.Fatalf("pin duplicated: %v", app.state.Favourites)
	}
	_, cmd := app.changeDirTo(filepath.Join(dir, "subdir"))
	applyNavigationCmd(app, cmd)
	app.leaderActive = true
	_, cmd = app.handleLeaderInput(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != dir {
		t.Fatalf("numbered jump opened %q", app.state.Cwd)
	}
	_, cmd = app.goBackHistory()
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != filepath.Join(dir, "subdir") {
		t.Fatal("jump lost navigation history")
	}
	app.state.Favourites = []string{filepath.Join(dir, "beta.txt")}
	_, cmd = app.runCommand(":jump 1")
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != dir || app.state.Files[app.state.Cursor].Name != "beta.txt" {
		t.Fatal("file favourite did not select its file")
	}
}

func TestBatchRenamePreviewIsScrollableAndCancelChangesNothing(t *testing.T) {
	app, dir := createTestApp(t)
	app.state.Width, app.state.Height = 60, 16
	for i := 0; i < 20; i++ {
		path := filepath.Join(dir, fmt.Sprintf("draft-%02d.txt", i))
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		app.state.Staged[path] = true
	}
	app.runCommand(":rename-regex ^draft- final-")
	if !strings.Contains(app.View(), "draft-00.txt → final-00.txt") {
		t.Fatal("preview omitted first mapping")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEnd})
	if !strings.Contains(app.View(), "draft-19.txt → final-19.txt") {
		t.Fatal("last mapping is unreachable")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if app.state.ConfirmAction != "" || len(app.state.ConfirmDetails) != 0 {
		t.Fatal("cancel retained pending rename")
	}
	if _, err := os.Stat(filepath.Join(dir, "draft-19.txt")); err != nil {
		t.Fatal("preview changed source", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "final-19.txt")); !os.IsNotExist(err) {
		t.Fatal("preview created destination", err)
	}
}

func TestPaletteShowsCustomActionUsageAndFitsSmallTerminals(t *testing.T) {
	app, _ := createTestApp(t)
	app.commandAliases = map[string]string{"project": "cd"}
	app.state.Mode = models.ModeCommandPalette
	app.state.PaletteResults = []string{"project", "preview"}
	app.hints.Preview = "alt+v"
	for _, size := range [][2]int{{100, 30}, {60, 16}, {32, 8}, {20, 6}} {
		app.state.Width, app.state.Height = size[0], size[1]
		view := app.View()
		if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
			t.Fatalf("palette exceeds %v", size)
		}
	}
	app.state.Width, app.state.Height = 100, 30
	view := app.View()
	for _, want := range []string{":project <path>", "Custom alias for cd", ":preview", "[alt+v]"} {
		if !strings.Contains(view, want) {
			t.Errorf("palette omitted %q", want)
		}
	}
}

func TestShellPathCompletionDeliversLiteralArguments(t *testing.T) {
	helper := shellTestHelper(t, "args")
	names := []string{"space name.txt", "semi;and&name.txt", "apostrophe's.txt"}
	if runtime.GOOS != "windows" {
		names = append(names, "dollar$(printf WRONG).txt", "star*[abc]$HOME.txt")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			cwd := t.TempDir()
			if err := os.WriteFile(filepath.Join(cwd, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			completed := autocompleteCommandText(":!"+helper+" ", cwd)
			for _, bounded := range []bool{false, true} {
				command := newShellCommand(strings.TrimPrefix(completed, ":!"))
				if bounded {
					command = newShellCommandContext(context.Background(), strings.TrimPrefix(completed, ":!"))
					configureCommandCancellation(command)
				}
				command.Dir = cwd
				output, err := command.CombinedOutput()
				if err != nil {
					t.Fatalf("execute %q: %v %s", completed, err, output)
				}
				var args []string
				if err := json.Unmarshal(output, &args); err != nil {
					t.Fatalf("decode %q: %v", output, err)
				}
				if len(args) != 1 || args[0] != name {
					t.Fatalf("%q delivered %#v, want %q (cancellable=%v)", completed, args, name, bounded)
				}
			}
		})
	}
}

func TestWindowsShellCompletionPreservesSeparatorsAndRejectsExpansion(t *testing.T) {
	for _, path := range []string{`C:\Users\someone\`, `C:\space dir\`, `parent\a&b.txt`, `parent\it's.txt`} {
		token, ok := shellPathCompletionToken(path, "windows")
		if !ok {
			t.Fatalf("rejected %q", path)
		}
		words := scanWindowsShellCompletionWords("tool " + token)
		if len(words) != 2 || words[1].value != path {
			t.Fatalf("round trip %q: %#v", path, words)
		}
	}
	for _, path := range []string{`%TEMP%.txt`, `!NAME!.txt`, "line\nbreak"} {
		if _, ok := shellPathCompletionToken(path, "windows"); ok {
			t.Fatalf("accepted expansion %q", path)
		}
	}
}

func TestPickerSearchDoesNotConsumeNavigationOrRemoveLetters(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Favourites = []string{"/jkmF"}
	app.state.Mode = models.ModeFavourites
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	for _, r := range "jkmF" {
		app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if app.state.FavouritesQuery != "jkmF" || len(app.state.Favourites) != 1 || app.state.Mode != models.ModeFavourites {
		t.Fatalf("search consumed command letters: query=%q favourites=%v mode=%v", app.state.FavouritesQuery, app.state.Favourites, app.state.Mode)
	}
	app.Update(tea.KeyMsg{Type: tea.KeyCtrlU})
	if app.state.FavouritesQuery != "" {
		t.Fatal("Ctrl+U did not clear picker search")
	}
	app.keys = LoadKeyMap(config.KeymapConfig{FinderDown: []string{"alt+j"}})
	app.state.Favourites = []string{"/one", "/two"}
	app.updateFavouritesFilter()
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}, Alt: true})
	if app.state.FavCursor != 1 {
		t.Fatal("picker ignored configured finder navigation")
	}
}

func TestMinimalFooterKeepsProgressAndCriticalErrorsVisible(t *testing.T) {
	app, _ := createTestApp(t)
	app.state.Width, app.state.Height = 80, 24
	app.state.MinimalChrome = true
	app.state.Jobs = []*models.Job{{Action: "copy", Status: models.JobStatusRunning, Completed: 2, Total: 5}}
	app.state.Staged[filepath.Join(app.state.Cwd, "alpha.txt")] = true
	app.state.Message = "Error: destination is read-only"
	view := app.View()
	for _, want := range []string{"copy 2/5", "Error: destination is read-only", "> 1"} {
		if !strings.Contains(view, want) {
			t.Errorf("footer or plain cursor omitted %q", want)
		}
	}
}

func TestCompletionReplacesUnfinishedQuotedArgumentEndingInSpace(t *testing.T) {
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, "project docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`:cd "project `, `:cd project\ `} {
		completed := autocompleteCommandText(input, cwd)
		args, err := parseCommandArgs(strings.TrimPrefix(completed, ":"))
		if err != nil || len(args) != 2 || args[1] != "project docs"+string(filepath.Separator) {
			t.Fatalf("%q completed to %q: %#v, %v", input, completed, args, err)
		}
	}
}
