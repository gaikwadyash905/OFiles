package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func createTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "alpha.txt"), []byte("alpha content"), 0o644); err != nil {
		t.Fatalf("failed creating alpha.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "beta.txt"), []byte("beta content long long long"), 0o644); err != nil {
		t.Fatalf("failed creating beta.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gamma.txt"), []byte("gamma"), 0o644); err != nil {
		t.Fatalf("failed creating gamma.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("failed creating .hidden.txt: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatalf("failed creating subdir: %v", err)
	}

	files, err := fs.ListDir(dir)
	if err != nil {
		t.Fatalf("ListDir failed: %v", err)
	}

	app := &App{
		state: models.UIState{
			Cwd:      dir,
			AllFiles: files,
			Files:    files,
			Cursor:   0,
			Mode:     models.ModeNormal,
			Staged:   make(map[string]bool),
			Width:    100,
			Height:   30,
		},
		keys:  DefaultKeyMap(),
		hints: DefaultKeyHints(),
	}
	app.applySearch()
	return app, dir
}

func sendKey(app *App, k string) *App {
	model, _ := app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	if keyMsg, ok := parseSpecialKeyMsg(k); ok {
		model, _ = app.Update(keyMsg)
	}
	return model.(*App)
}

func parseSpecialKeyMsg(k string) (tea.KeyMsg, bool) {
	switch k {
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}, true
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}, true
	case "backspace":
		return tea.KeyMsg{Type: tea.KeyBackspace}, true
	case "ctrl+d":
		return tea.KeyMsg{Type: tea.KeyCtrlD}, true
	case "ctrl+u":
		return tea.KeyMsg{Type: tea.KeyCtrlU}, true
	case "ctrl+f":
		return tea.KeyMsg{Type: tea.KeyCtrlF}, true
	case "ctrl+b":
		return tea.KeyMsg{Type: tea.KeyCtrlB}, true
	}
	return tea.KeyMsg{}, false
}

func TestVimMotions(t *testing.T) {
	app, _ := createTestApp(t)
	if len(app.state.Files) < 3 {
		t.Fatalf("expected at least 3 files, got %d", len(app.state.Files))
	}

	// Move down with j
	app = sendKey(app, "j")
	if app.state.Cursor != 1 {
		t.Errorf("expected cursor 1 after j, got %d", app.state.Cursor)
	}

	// G should jump to bottom
	app = sendKey(app, "G")
	if app.state.Cursor != len(app.state.Files)-1 {
		t.Errorf("expected cursor at bottom (%d), got %d", len(app.state.Files)-1, app.state.Cursor)
	}

	// gg sequence should jump to top
	app = sendKey(app, "g")
	if app.state.PendingKey != "g" {
		t.Errorf("expected pending key 'g', got %q", app.state.PendingKey)
	}
	app = sendKey(app, "g")
	if app.state.Cursor != 0 {
		t.Errorf("expected cursor 0 after gg, got %d", app.state.Cursor)
	}
}

func TestVimVisualMode(t *testing.T) {
	app, dir := createTestApp(t)

	// Enter visual mode with v
	app = sendKey(app, "v")
	if app.state.Mode != models.ModeVisual {
		t.Fatalf("expected ModeVisual, got %v", app.state.Mode)
	}
	if app.state.VisualAnchor != 0 {
		t.Errorf("expected VisualAnchor 0, got %d", app.state.VisualAnchor)
	}

	// Move down with j to select range [0, 1]
	app = sendKey(app, "j")
	if app.state.Cursor != 1 {
		t.Errorf("expected Cursor 1, got %d", app.state.Cursor)
	}

	// Stage range with space
	app = sendKey(app, " ")
	if app.state.Mode != models.ModeNormal {
		t.Errorf("expected ModeNormal after staging visual range, got %v", app.state.Mode)
	}

	// Check that items 0 and 1 are staged
	path0 := filepath.Join(dir, app.state.Files[0].Name)
	path1 := filepath.Join(dir, app.state.Files[1].Name)
	if !app.state.Staged[path0] || !app.state.Staged[path1] {
		t.Errorf("expected items in visual range to be staged")
	}
}

func TestVimInlineRename(t *testing.T) {
	app, dir := createTestApp(t)

	// Position on alpha.txt
	for i, f := range app.state.Files {
		if f.Name == "alpha.txt" {
			app.state.Cursor = i
			break
		}
	}

	// Press r to rename
	app = sendKey(app, "r")
	if app.state.Mode != models.ModeRename {
		t.Fatalf("expected ModeRename, got %v", app.state.Mode)
	}
	if app.state.RenameInput != "alpha.txt" {
		t.Errorf("expected prefilled rename input 'alpha.txt', got %q", app.state.RenameInput)
	}

	// Modify input to alpha_renamed.txt
	app.state.RenameInput = "alpha_renamed.txt"
	app = sendKey(app, "enter")

	if app.state.Mode != models.ModeNormal {
		t.Errorf("expected ModeNormal after rename confirm, got %v", app.state.Mode)
	}

	// Verify file was renamed on disk
	if _, err := os.Stat(filepath.Join(dir, "alpha_renamed.txt")); os.IsNotExist(err) {
		t.Errorf("expected alpha_renamed.txt to exist on disk")
	}
}

func TestVimPendingSequences(t *testing.T) {
	app, dir := createTestApp(t)

	// zh should toggle hidden files
	hasHiddenBefore := false
	for _, f := range app.state.Files {
		if f.Name == ".hidden.txt" {
			hasHiddenBefore = true
		}
	}
	if hasHiddenBefore {
		t.Errorf(".hidden.txt should be hidden by default")
	}

	app = sendKey(app, "z")
	app = sendKey(app, "h")

	if !app.state.ShowHidden {
		t.Errorf("expected ShowHidden true after zh")
	}
	hasHiddenAfter := false
	for _, f := range app.state.Files {
		if f.Name == ".hidden.txt" {
			hasHiddenAfter = true
		}
	}
	if !hasHiddenAfter {
		t.Errorf("expected .hidden.txt to be visible after zh")
	}

	// yy should yank (stage) current item
	app = sendKey(app, "y")
	app = sendKey(app, "y")

	f0 := app.state.Files[0].Name
	if !app.state.Staged[filepath.Join(dir, f0)] {
		t.Errorf("expected item %s to be staged after yy", f0)
	}

	// sn should set sort mode to name
	app = sendKey(app, "s")
	app = sendKey(app, "n")
	if app.state.SortMode != "name" {
		t.Errorf("expected SortMode name, got %q", app.state.SortMode)
	}
}

func TestVimCommandAliases(t *testing.T) {
	app, _ := createTestApp(t)

	// Enter command mode
	app = sendKey(app, ":")
	if app.state.Mode != models.ModeCommand {
		t.Fatalf("expected ModeCommand, got %v", app.state.Mode)
	}

	// Test :vs (toggle preview)
	model, _ := app.runCommand(":vs")
	app = model.(*App)
	if !app.state.ShowPreview {
		t.Errorf("expected ShowPreview true after :vs")
	}

	// Test :set hidden
	model, _ = app.runCommand(":set hidden")
	app = model.(*App)
	if !app.state.ShowHidden {
		t.Errorf("expected ShowHidden true after :set hidden")
	}
}

func TestYNConfirmation(t *testing.T) {
	app, _ := createTestApp(t)
	deleted := false
	app.setConfirmation("Delete test item?", models.ConfirmTierHigh, "DELETE", func() error {
		deleted = true
		return nil
	})

	if app.state.ConfirmAction == "" {
		t.Fatalf("expected ConfirmAction to be set")
	}

	// Press y to confirm
	app = sendKey(app, "y")
	if !deleted {
		t.Errorf("expected destructor to run on 'y' keypress")
	}
	if app.state.ConfirmAction != "" {
		t.Errorf("expected ConfirmAction to be cleared after confirmation")
	}
}

func TestImagePreviewText(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "test.png")
	// Minimal 1x1 PNG file
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
		0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
		0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
	}
	if err := os.WriteFile(imgPath, pngBytes, 0o644); err != nil {
		t.Fatalf("failed creating test png: %v", err)
	}

	previewText, err := renderImagePreviewText(imgPath, 40, 20)
	if err != nil {
		t.Fatalf("renderImagePreviewText failed: %v", err)
	}
	if previewText == "" {
		t.Errorf("expected non-empty preview text")
	}
}
