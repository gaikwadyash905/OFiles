package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestUISnapshotTransitions(t *testing.T) {
	base := models.UIState{
		Cwd:       "/tmp/work",
		Files:     []models.FileInfo{{Name: "alpha.txt", IsDir: false}, {Name: "dir", IsDir: true}},
		AllFiles:  []models.FileInfo{{Name: "alpha.txt", IsDir: false}, {Name: "dir", IsDir: true}},
		Cursor:    0,
		Width:     120,
		Height:    30,
		ShowIcons: false,
		Staged:    map[string]bool{},
	}

	cases := []struct {
		name  string
		state models.UIState
	}{
		{name: "normal", state: base},
		{name: "command", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeCommand
			s.Command = ":cp a b"
		})},
		{name: "search", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeSearch
			s.Search = "/alp"
			s.Files = []models.FileInfo{{Name: "alpha.txt", IsDir: false}}
		})},
		{name: "finder", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeFZF
			s.FzfQuery = "theme"
			s.FzfResults = []string{"themes/catppuccin-mocha.lua", "themes/kanagawa.lua", "themes/tokyo-night.lua"}
			s.FzfMatchCount = len(s.FzfResults)
			s.FzfCursor = 1
		})},
		{name: "staged", state: with(base, func(s *models.UIState) {
			s.Staged = map[string]bool{filepath.Join(s.Cwd, "alpha.txt"): true}
		})},
		{name: "git-conflict", state: with(base, func(s *models.UIState) {
			s.Mode = models.ModeGitConflict
			s.GitConflicts = []string{"alpha.txt", "dir/conflict.txt"}
			s.GitConflictCursor = 1
		})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rendered := renderMillerLayout(tc.state, DefaultKeyHints())
			rendered = normalizeUISnapshot(rendered)
			switch tc.name {
			case "command":
				if !strings.Contains(rendered, "COMMAND") || !strings.Contains(rendered, ":cp a b") {
					t.Fatalf("command mode feedback is not visible: %q", rendered)
				}
			case "search":
				if !strings.Contains(rendered, "SEARCH (1)") || !strings.Contains(rendered, "/alp") || !strings.Contains(rendered, "1 match") {
					t.Fatalf("search mode feedback is not visible: %q", rendered)
				}
			}
			snapshotPath := filepath.Join("testdata", "snapshots", tc.name+".snap")
			if os.Getenv("UPDATE_SNAPSHOTS") == "1" {
				if err := os.WriteFile(snapshotPath, []byte(rendered), 0o644); err != nil {
					t.Fatalf("update snapshot %s: %v", snapshotPath, err)
				}
			}
			expected, err := os.ReadFile(snapshotPath)
			if err != nil {
				t.Fatalf("read snapshot %s: %v (run with UPDATE_SNAPSHOTS=1 once)", snapshotPath, err)
			}
			if rendered != normalizeUISnapshot(string(expected)) {
				t.Fatalf("snapshot mismatch for %s", tc.name)
			}
		})
	}
}

func normalizeUISnapshot(rendered string) string {
	lines := strings.Split(rendered, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " \t\r")
	}
	return strings.Join(lines, "\n")
}

func TestMinimalChromeKeepsInteractiveInputVisible(t *testing.T) {
	base := models.UIState{
		Cwd:           "/tmp/work",
		Files:         []models.FileInfo{{Name: "alpha.txt"}},
		AllFiles:      []models.FileInfo{{Name: "alpha.txt"}},
		Width:         80,
		Height:        24,
		MinimalChrome: true,
		Staged:        map[string]bool{},
	}
	for _, size := range []struct{ width, height int }{{80, 24}, {60, 16}} {
		for _, tc := range []struct {
			name string
			mode models.Mode
			text string
		}{
			{name: "command", mode: models.ModeCommand, text: ":cp alpha beta"},
			{name: "search", mode: models.ModeSearch, text: "/alpha"},
			{name: "rename", mode: models.ModeRename, text: "beta.txt"},
		} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.width, size.height, tc.name), func(t *testing.T) {
				state := base
				state.Width, state.Height = size.width, size.height
				state.Mode = tc.mode
				switch tc.mode {
				case models.ModeCommand:
					state.Command = tc.text
				case models.ModeSearch:
					state.Search = tc.text
				case models.ModeRename:
					state.RenameInput = tc.text
				}
				rendered := renderMillerLayout(state, DefaultKeyHints())
				if !strings.Contains(rendered, tc.text) {
					t.Fatalf("minimal chrome hid active %s input %q: %q", tc.name, tc.text, rendered)
				}
				if tc.mode == models.ModeCommand && !strings.Contains(rendered, "CMD:") {
					t.Fatalf("minimal chrome hid command mode status: %q", rendered)
				}
				if tc.mode == models.ModeSearch && !strings.Contains(rendered, "SEARCH:") {
					t.Fatalf("minimal chrome hid search mode status: %q", rendered)
				}
				if got := lipgloss.Height(rendered); got != size.height {
					t.Fatalf("minimal chrome used %d rows at %dx%d, want all %d", got, size.width, size.height, size.height)
				}
			})
		}
	}
}

func TestDefaultChromeKeepsCommandAndSearchPromptsVisible(t *testing.T) {
	for _, size := range []struct{ width, height int }{{80, 30}, {80, 24}, {120, 30}} {
		for _, tc := range []struct {
			name string
			mode models.Mode
			text string
		}{
			{name: "command", mode: models.ModeCommand, text: ":q"},
			{name: "search", mode: models.ModeSearch, text: "/needle"},
		} {
			t.Run(fmt.Sprintf("%dx%d/%s", size.width, size.height, tc.name), func(t *testing.T) {
				state := models.UIState{
					Cwd:      "/tmp/work",
					Files:    []models.FileInfo{{Name: "alpha.txt"}, {Name: "beta.txt"}},
					AllFiles: []models.FileInfo{{Name: "alpha.txt"}, {Name: "beta.txt"}},
					Width:    size.width,
					Height:   size.height,
					Mode:     tc.mode,
					Staged:   map[string]bool{},
				}
				if tc.mode == models.ModeCommand {
					state.Command = tc.text
				} else {
					state.Search = tc.text
				}
				rendered := renderMillerLayout(state, DefaultKeyHints())
				label := "COMMAND"
				if tc.mode == models.ModeSearch {
					label = "SEARCH"
				}
				if !strings.Contains(rendered, label) || !strings.Contains(rendered, tc.text) {
					t.Fatalf("default chrome clipped active %s prompt at %dx%d: %q", tc.name, size.width, size.height, rendered)
				}
			})
		}
	}
}

func TestShortTerminalKeepsInputPromptAheadOfOversizedPathHeader(t *testing.T) {
	previousPathRowHeight := PathRowHeight
	PathRowHeight = 9 // A large configured UI scale.
	t.Cleanup(func() { PathRowHeight = previousPathRowHeight })

	for _, height := range []int{5, 6, 7, 8, 9, 10, 12} {
		for _, tc := range []struct {
			name string
			mode models.Mode
			text string
		}{
			{name: "command", mode: models.ModeCommand, text: ":q"},
			{name: "search", mode: models.ModeSearch, text: "/needle"},
		} {
			t.Run(fmt.Sprintf("%d/%s", height, tc.name), func(t *testing.T) {
				state := models.UIState{
					Cwd:      "/tmp/work",
					Files:    []models.FileInfo{{Name: "alpha.txt"}},
					AllFiles: []models.FileInfo{{Name: "alpha.txt"}},
					Width:    80,
					Height:   height,
					Mode:     tc.mode,
					Staged:   map[string]bool{},
				}
				if tc.mode == models.ModeCommand {
					state.Command = tc.text
				} else {
					state.Search = tc.text
				}
				rendered := renderMillerLayout(state, DefaultKeyHints())
				label := "COMMAND"
				if tc.mode == models.ModeSearch {
					label = "SEARCH"
				}
				if !strings.Contains(rendered, label) || !strings.Contains(rendered, tc.text) {
					t.Fatalf("short terminal clipped active %s prompt: %q", tc.name, rendered)
				}
				if got := lipgloss.Height(rendered); got != state.Height {
					t.Fatalf("short terminal used %d rows, want %d", got, state.Height)
				}
			})
		}
	}
}

func TestBareCommandAndSearchKeysShowPromptWithMinimalChrome(t *testing.T) {
	app, _ := createTestApp(t)
	app.showKeyHelp = false
	app.state.Width, app.state.Height = 60, 16
	app.state.MinimalChrome = true

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(":")})
	commandView := normalizeUISnapshot(app.View())
	commandPromptVisible := false
	for _, line := range strings.Split(commandView, "\n") {
		if strings.Contains(line, "COMMAND") && strings.Contains(line, ":") {
			commandPromptVisible = true
			break
		}
	}
	if app.state.Mode != models.ModeCommand || !commandPromptVisible {
		t.Fatalf("colon did not show an active command prompt: mode=%v view=%q", app.state.Mode, commandView)
	}

	app.Update(tea.KeyMsg{Type: tea.KeyEsc})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	searchView := normalizeUISnapshot(app.View())
	searchPromptVisible := false
	for _, line := range strings.Split(searchView, "\n") {
		if strings.Contains(line, "SEARCH (") && strings.Contains(line, "/") {
			searchPromptVisible = true
			break
		}
	}
	if app.state.Mode != models.ModeSearch || !searchPromptVisible {
		t.Fatalf("slash did not show an active search prompt: mode=%v view=%q", app.state.Mode, searchView)
	}
}

func with(base models.UIState, mutate func(*models.UIState)) models.UIState {
	clone := base
	clone.Files = append([]models.FileInfo(nil), base.Files...)
	clone.AllFiles = append([]models.FileInfo(nil), base.AllFiles...)
	clone.Staged = map[string]bool{}
	for k, v := range base.Staged {
		clone.Staged[k] = v
	}
	mutate(&clone)
	return clone
}
