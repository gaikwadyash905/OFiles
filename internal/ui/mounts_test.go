package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestOpenMountsLoadsPlatformMountsIntoPicker(t *testing.T) {
	app, _ := createTestApp(t)
	if cmd := app.openMounts(); cmd != nil {
		t.Fatal("opening mounts unexpectedly returned an asynchronous command")
	}
	if app.state.Mode != models.ModeMounts {
		t.Fatalf("openMounts() left mode %v with message %q", app.state.Mode, app.state.Message)
	}
	if len(app.state.Mounts) == 0 {
		t.Fatal("mount picker opened without any platform mounts")
	}
	available, err := fs.ListMounts()
	if err != nil {
		t.Fatal(err)
	}
	if len(app.state.Mounts) != len(available) {
		t.Fatalf("picker has %d mounts, platform returned %d", len(app.state.Mounts), len(available))
	}
	for index, mount := range available {
		if app.state.Mounts[index] != mount {
			t.Fatalf("picker mount %d = %q, platform returned %q", index, app.state.Mounts[index], mount)
		}
	}
}

func TestMountPickerFiltersAndNavigatesToSelectedMount(t *testing.T) {
	app, _ := createTestApp(t)
	root := t.TempDir()
	first := filepath.Join(root, "alpha mount")
	second := filepath.Join(root, "second mount z9q7")
	for _, path := range []string{first, second} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	app.state.Mode = models.ModeMounts
	app.state.Mounts = []string{first, second}
	app.state.MountCursor = 1

	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("z9q7")})
	if got := app.mountsView(); len(got) != 1 || got[0] != second || app.state.MountCursor != 0 {
		t.Fatalf("filtered mounts=%v cursor=%d, want only %q at 0", got, app.state.MountCursor, second)
	}
	_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEnter})
	applyNavigationCmd(app, cmd)
	if app.state.Cwd != second || app.state.Mode != models.ModeNormal {
		t.Fatalf("mount selection ended at %q in mode %v", app.state.Cwd, app.state.Mode)
	}
}
