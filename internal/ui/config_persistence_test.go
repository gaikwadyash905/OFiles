package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNoConfigPreventsRuntimeWrites(t *testing.T) {
	app, _ := createTestApp(t)
	app.configPath = filepath.Join(t.TempDir(), "config.json")
	app.configWritable = false
	app.saveRuntimeConfig()
	app.saveFavourites()
	if _, err := os.Stat(app.configPath); !os.IsNotExist(err) {
		t.Fatalf("no-config wrote settings: %v", err)
	}
}

func TestConfigSaveFailuresAreReturned(t *testing.T) {
	app, _ := createTestApp(t)
	parent := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(parent, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.configPath = filepath.Join(parent, "config.json")
	app.configWritable = true

	if err := app.saveRuntimeConfig(); err == nil {
		t.Fatal("saveRuntimeConfig() succeeded with an invalid parent directory")
	}
	if err := app.saveFavourites(); err == nil {
		t.Fatal("saveFavourites() succeeded with an invalid parent directory")
	}
}

func TestRuntimeConfigDoesNotReplaceMalformedConfig(t *testing.T) {
	app, _ := createTestApp(t)
	app.configPath = filepath.Join(t.TempDir(), "config.json")
	app.configWritable = true
	want := []byte("{broken json")
	if err := os.WriteFile(app.configPath, want, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := app.saveRuntimeConfig(); err == nil {
		t.Fatal("saveRuntimeConfig() succeeded with malformed settings")
	}
	got, err := os.ReadFile(app.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("malformed config was modified: got %q, want %q", got, want)
	}
}

func TestWriteCommandReportsConfigSaveFailure(t *testing.T) {
	app, _ := createTestApp(t)
	parent := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(parent, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.configPath = filepath.Join(parent, "config.json")
	app.configWritable = true
	_, _ = app.runCommand("w")
	if app.state.Message == "Saved runtime config" || app.state.Message == "" {
		t.Fatalf("expected visible save error, got %q", app.state.Message)
	}
	if !strings.Contains(app.state.Message, "Could not save runtime config") {
		t.Fatalf("unexpected message: %q", app.state.Message)
	}
}

func TestWriteQuitDoesNotQuitAfterSaveFailure(t *testing.T) {
	app, _ := createTestApp(t)
	parent := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(parent, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.configPath = filepath.Join(parent, "config.json")
	app.configWritable = true
	_, cmd := app.runCommand("wq")
	if cmd != nil {
		t.Fatal("wq returned a quit command after config save failure")
	}
	if !strings.Contains(app.state.Message, "Could not save runtime config") {
		t.Fatalf("unexpected message: %q", app.state.Message)
	}
}

func TestRuntimeSortPreferenceSavesAndRestoresOnStartup(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	app, _ := createTestApp(t)
	app.configPath = configPath
	app.configWritable = true
	app.state.SortMode = "ext"
	app.state.SortReverse = true
	app.state.ShowHidden = true
	app.state.ShowIcons = false
	app.state.ShowPreview = true
	app.state.ShowSizes = true
	if err := app.saveRuntimeConfig(); err != nil {
		t.Fatal(err)
	}

	startDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(startDir, ".hidden-entry"), []byte("hidden"), 0o600); err != nil {
		t.Fatal(err)
	}
	restarted, err := newAppModelWithListing(startDir, AppOptions{ConfigPath: configPath, UseConfig: true, ShowIcons: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	if restarted.state.SortMode != "ext" || !restarted.state.SortReverse || !restarted.state.ShowHidden || restarted.state.ShowIcons || !restarted.state.ShowPreview || !restarted.state.ShowSizes {
		t.Fatalf("restored view preferences: sort=%q reverse=%v showHidden=%v showIcons=%v showPreview=%v showSizes=%v", restarted.state.SortMode, restarted.state.SortReverse, restarted.state.ShowHidden, restarted.state.ShowIcons, restarted.state.ShowPreview, restarted.state.ShowSizes)
	}
	if len(restarted.state.Files) != 1 || restarted.state.Files[0].Name != ".hidden-entry" {
		t.Fatalf("hidden-file preference was not applied at startup: %+v", restarted.state.Files)
	}
}
