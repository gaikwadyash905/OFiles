package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMigratesLegacyConfigVersion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{
		"show_preview_text": false,
		"favourites": ["~/demo"],
		"file_ops": {
			"conflict_policy": "rename"
		}
	}`)
	if err := os.WriteFile(path, legacy, 0o644); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	if cfg.Version != CurrentVersion {
		t.Fatalf("expected version %d, got %d", CurrentVersion, cfg.Version)
	}
	if cfg.FileOps.BufferSize != 256*1024 {
		t.Fatalf("expected default buffer size, got %d", cfg.FileOps.BufferSize)
	}
	if cfg.FileOps.Workers != 2 {
		t.Fatalf("expected default workers, got %d", cfg.FileOps.Workers)
	}
	if cfg.FileOps.RetryLimit != 2 {
		t.Fatalf("expected default retry limit, got %d", cfg.FileOps.RetryLimit)
	}

	if err := cfg.Save(path); err != nil {
		t.Fatalf("save migrated config: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved config: %v", err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatalf("decode saved config: %v", err)
	}
	if version, ok := saved["version"].(float64); !ok || int(version) != CurrentVersion {
		t.Fatalf("expected saved version %d, got %#v", CurrentVersion, saved["version"])
	}
}

func TestLoadWithKeymapMergesSiblingFile(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "config.json")
	keymapPath := filepath.Join(dir, "keymap.json")
	fileopsPath := filepath.Join(dir, "fileops.json")
	extensionsPath := filepath.Join(dir, "extensions.json")
	themePath := filepath.Join(dir, "theme.json")
	iconsPath := filepath.Join(dir, "icons.json")
	settings := []byte(`{
		"show_preview_text": true,
		"favourites": [],
		"file_ops": {
			"conflict_policy": "overwrite"
		}
	}`)
	keymap := []byte(`{
		"back": ["ctrl+b"],
		"forward": ["ctrl+f"]
	}`)
	fileops := []byte(`{
		"conflict_policy": "rename",
		"buffer_size": 4096,
		"workers": 4,
		"retry_limit": 5,
		"resume": false
	}`)
	extensions := []byte(`{
		"hooks": [{"event":"on-enter-dir","command":"echo hi"}],
		"preview_providers": [],
		"hook_timeout_ms": 8123
	}`)
	_ = os.WriteFile(themePath, []byte(`{}`), 0o644)
	_ = os.WriteFile(iconsPath, []byte(`{}`), 0o644)
	if err := os.WriteFile(settingsPath, settings, 0o644); err != nil {
		t.Fatalf("write settings config: %v", err)
	}
	if err := os.WriteFile(keymapPath, keymap, 0o644); err != nil {
		t.Fatalf("write keymap config: %v", err)
	}
	if err := os.WriteFile(fileopsPath, fileops, 0o644); err != nil {
		t.Fatalf("write fileops config: %v", err)
	}
	if err := os.WriteFile(extensionsPath, extensions, 0o644); err != nil {
		t.Fatalf("write extensions config: %v", err)
	}

	cfg := LoadOrDefault(settingsPath)
	if len(cfg.Keymap.Back) != 1 || cfg.Keymap.Back[0] != "ctrl+b" {
		t.Fatalf("expected split keymap back binding, got %#v", cfg.Keymap.Back)
	}
	if len(cfg.Keymap.Forward) != 1 || cfg.Keymap.Forward[0] != "ctrl+f" {
		t.Fatalf("expected split keymap forward binding, got %#v", cfg.Keymap.Forward)
	}
	if cfg.FileOps.ConflictPolicy != "rename" || cfg.FileOps.BufferSize != 4096 || cfg.FileOps.Workers != 4 || cfg.FileOps.RetryLimit != 5 || cfg.FileOps.Resume {
		t.Fatalf("expected split fileops settings, got %#v", cfg.FileOps)
	}
	if cfg.HookTimeoutMS != 8123 || len(cfg.Hooks) != 1 || cfg.Hooks[0].Event != "on-enter-dir" {
		t.Fatalf("expected split extension settings, got %#v %#v", cfg.HookTimeoutMS, cfg.Hooks)
	}
	if err := cfg.SaveSettings(settingsPath); err != nil {
		t.Fatalf("save split settings: %v", err)
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("read split settings: %v", err)
	}
	if json.Valid(data) == false {
		t.Fatalf("saved settings should remain valid json")
	}
	if bytes.Contains(data, []byte("\"zoom_in\"")) {
		t.Fatalf("settings file should not contain keymap data")
	}
}

func TestLoadOrDefaultBootstrapsFromSectionFiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	keymapPath := filepath.Join(dir, "keymap.json")
	if err := os.WriteFile(keymapPath, []byte(`{"back":["ctrl+b"]}`), 0o644); err != nil {
		t.Fatalf("write keymap config: %v", err)
	}

	cfg := LoadOrDefault(configPath)
	if len(cfg.Keymap.Back) != 1 || cfg.Keymap.Back[0] != "ctrl+b" {
		t.Fatalf("expected keymap bootstrap from section file, got %#v", cfg.Keymap.Back)
	}
	if cfg.ShowPreviewText != true {
		t.Fatalf("expected default app settings when base file is missing")
	}
}
