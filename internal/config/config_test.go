package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDefaultPathUsesPlatformUserConfigDirectory(t *testing.T) {
	root := t.TempDir()
	var userConfigDir string
	switch runtime.GOOS {
	case "windows":
		t.Setenv("APPDATA", root)
		t.Setenv("XDG_CONFIG_HOME", "")
		userConfigDir = root
	case "darwin":
		t.Setenv("HOME", root)
		t.Setenv("XDG_CONFIG_HOME", "")
		userConfigDir = filepath.Join(root, "Library", "Application Support")
	default:
		t.Setenv("XDG_CONFIG_HOME", root)
		userConfigDir = root
	}

	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(userConfigDir, "ofiles", "config.json")
	if got != want {
		t.Fatalf("DefaultPath() = %q, want %q", got, want)
	}
}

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

func TestShowPreviewTextDefaultsOnOmissionButHonorsExplicitFalse(t *testing.T) {
	for _, test := range []struct {
		name string
		data string
		want bool
	}{
		{name: "omitted", data: `{"version":4}`, want: true},
		{name: "explicit false", data: `{"version":4,"show_preview_text":false}`, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(test.data), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.ShowPreviewText != test.want {
				t.Fatalf("ShowPreviewText = %v, want %v", cfg.ShowPreviewText, test.want)
			}
		})
	}
}

func TestLoadRejectsUnknownSettingsKeysAndNewerConfigVersions(t *testing.T) {
	for _, test := range []struct {
		name string
		data string
		want string
	}{
		{name: "top-level", data: `{"version":4,"miniml_chrome":true}`, want: `unknown field "miniml_chrome"`},
		{name: "custom file operations decoder", data: `{"version":4,"file_ops":{"workres":4}}`, want: `unknown field "workres"`},
		{name: "nested preview provider", data: `{"version":4,"preview_providers":[{"commnd":"bat"}]}`, want: `unknown field "commnd"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(test.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("misspelled settings key error = %v, want %q", err, test.want)
			}
		})
	}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"version":5,"show_preview_text":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "newer than supported version") {
		t.Fatalf("newer config version error = %v", err)
	}
}

func TestLoadWithKeymapRejectsUnknownSiblingSettingsKeys(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"version":4}`), 0o600); err != nil {
		t.Fatal(err)
	}
	keymapPath := filepath.Join(dir, "keymap.json")
	if err := os.WriteFile(keymapPath, []byte(`{"reload_confg":["f5"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrDefault(configPath); err == nil || !strings.Contains(err.Error(), `unknown field "reload_confg"`) {
		t.Fatalf("misspelled keymap key error = %v", err)
	}
}

func TestBundledDefaultConfigKeepsTextPreviewsEnabled(t *testing.T) {
	path := filepath.Join("..", "..", "config", "default.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ShowPreviewText {
		t.Fatal("bundled default config disables text previews")
	}
}

func TestExplicitZeroRetryLimitDisablesRetries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"file_ops":{"retry_limit":0}}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FileOps.RetryLimit != 0 {
		t.Fatalf("explicit retry_limit 0 became %d", cfg.FileOps.RetryLimit)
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
		"back": ["alt+b"],
		"forward": ["alt+f"]
	}`)
	fileops := []byte(`{
		"conflict_policy": "rename",
		"buffer_size": 4096,
		"workers": 4,
		"retry_limit": 0,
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

	cfg, err := LoadOrDefault(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Keymap.Back) != 1 || cfg.Keymap.Back[0] != "alt+b" {
		t.Fatalf("expected split keymap back binding, got %#v", cfg.Keymap.Back)
	}
	if len(cfg.Keymap.Forward) != 1 || cfg.Keymap.Forward[0] != "alt+f" {
		t.Fatalf("expected split keymap forward binding, got %#v", cfg.Keymap.Forward)
	}
	if cfg.FileOps.ConflictPolicy != "rename" || cfg.FileOps.BufferSize != 4096 || cfg.FileOps.Workers != 4 || cfg.FileOps.RetryLimit != 0 || cfg.FileOps.Resume {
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

func TestLoadWithKeymapAppliesLuaOverlayAndLocalModules(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{
		"show_preview_text": false,
		"sort_mode": "time",
		"theme_pack": {"red":"#ff0000", "green":"#008800"}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keymap.json"), []byte(`{"down":["n"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.lua"), []byte(`return {green = "#a6e3a1", purple = "#cba6f7"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initLua := `
local palette = require("theme")
return {
  show_preview_text = true,
  show_sizes = true,
  border_style = "double",
  sort_mode = "name",
  keymap = { up = {"w"}, down = {"j"}, finder_up = {"alt+k"}, finder_down = {"alt+j"} },
  layout = { parent = 1, current = 5, preview = 4 },
  theme_pack = palette,
  favourites = {"~/work", "/tmp"},
  icon_pack = { exts = { nix = "NIX" } },
  file_ops = { conflict_policy = "rename", retry_limit = 0 },
}
`
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(initLua), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadOrDefault(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ShowPreviewText || !cfg.ShowSizes || cfg.SortMode != "name" {
		t.Fatalf("Lua settings did not override JSON settings: preview=%t sizes=%t sort=%q", cfg.ShowPreviewText, cfg.ShowSizes, cfg.SortMode)
	}
	if cfg.BorderStyle != "double" {
		t.Fatalf("Lua border style = %q, want double", cfg.BorderStyle)
	}
	if cfg.ThemePack.Green != "#a6e3a1" || cfg.ThemePack.Purple != "#cba6f7" || cfg.ThemePack.Red != "#ff0000" {
		t.Fatalf("Lua theme overlay failed to merge: %#v", cfg.ThemePack)
	}
	if len(cfg.Keymap.Up) != 1 || cfg.Keymap.Up[0] != "w" || len(cfg.Keymap.Down) != 1 || cfg.Keymap.Down[0] != "j" {
		t.Fatalf("Lua keymap overlay failed: %#v", cfg.Keymap)
	}
	if len(cfg.Keymap.FinderUp) != 1 || cfg.Keymap.FinderUp[0] != "alt+k" || len(cfg.Keymap.FinderDown) != 1 || cfg.Keymap.FinderDown[0] != "alt+j" {
		t.Fatalf("Lua fuzzy finder keymap overlay failed: up=%v down=%v", cfg.Keymap.FinderUp, cfg.Keymap.FinderDown)
	}
	if cfg.FileOps.ConflictPolicy != "rename" || cfg.FileOps.RetryLimit != 0 {
		t.Fatalf("Lua file operation overlay failed: %#v", cfg.FileOps)
	}
	if cfg.Layout != (LayoutConfig{Parent: 1, Current: 5, Preview: 4}) {
		t.Fatalf("Lua layout overlay failed: %#v", cfg.Layout)
	}
	if len(cfg.Favourites) != 2 || cfg.Favourites[0] != filepath.Join(mustHomeDir(t), "work") {
		t.Fatalf("Lua favourites were not normalized: %#v", cfg.Favourites)
	}
	if cfg.IconPack.Exts["nix"] != "NIX" {
		t.Fatalf("Lua icon override missing: %#v", cfg.IconPack.Exts)
	}
}

func TestReloadedLuaConfigReexecutesRequiredPaletteModule(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	initPath := filepath.Join(dir, "init.lua")
	if err := os.WriteFile(initPath, []byte("return { theme_pack = require(\"themes.palette\") }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	themeDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	palettePath := filepath.Join(themeDir, "palette.lua")
	writePalette := func(color string) {
		t.Helper()
		body := "return { background = \"#101010\", foreground = \"" + color + "\" }\n"
		if err := os.WriteFile(palettePath, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writePalette("#eeeeee")
	first, err := LoadOrDefault(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.ThemePack.Foreground != "#eeeeee" {
		t.Fatalf("initial palette foreground = %q", first.ThemePack.Foreground)
	}

	writePalette("#ff00ff")
	second, err := LoadOrDefault(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if second.ThemePack.Foreground != "#ff00ff" {
		t.Fatalf("reloaded palette foreground = %q, want updated module value", second.ThemePack.Foreground)
	}
}

func TestLuaEmptyKeyBindingIsPreserved(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte("return { keymap = { up = {} } }\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadWithKeymap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Keymap.Up == nil || len(cfg.Keymap.Up) != 0 {
		t.Fatalf("explicit empty Lua key list = %#v, want a preserved empty list", cfg.Keymap.Up)
	}
}

func TestLuaConfigRejectsUnknownBorderStyle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "init.lua")
	if err := os.WriteFile(path, []byte(`return { border_style = "wavy" }`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyLuaConfig(Default(), path); err == nil || !strings.Contains(err.Error(), "border_style") {
		t.Fatalf("invalid border style error = %v, want validation error", err)
	}
}

func TestBundledLuaConfigExampleLoads(t *testing.T) {
	cfg := Default()
	path := filepath.Join("..", "..", "config", "init.lua")
	if err := applyLuaConfig(cfg, path); err != nil {
		t.Fatalf("load bundled Lua config: %v", err)
	}
	if cfg.ThemePack.HighlightDark != "#89b4fa" || cfg.Keymap.PreviewDown[0] != "ctrl+e" || cfg.FileOps.ConflictPolicy != "rename" {
		t.Fatalf("bundled Lua example settings missing: theme=%#v keymap=%#v fileops=%#v", cfg.ThemePack, cfg.Keymap, cfg.FileOps)
	}
	wantPreviewProviders := 1
	if runtime.GOOS == "windows" && os.Getenv("SHELL") == "" {
		wantPreviewProviders = 0
	}
	if len(cfg.PreviewProviders) != wantPreviewProviders || (wantPreviewProviders == 1 && (cfg.PreviewProviders[0].Name != "bat" || !strings.Contains(cfg.PreviewProviders[0].Command, "OFILES_PATH"))) {
		t.Fatalf("bundled Lua config is missing optional bat previews: %#v", cfg.PreviewProviders)
	}
}

func TestBundledLuaProfilePreservesJsonPreviewProvidersOnWindowsCmd(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("SHELL") != "" {
		t.Skip("only the default Windows cmd profile omits the POSIX bat provider")
	}
	cfg := Default()
	cfg.PreviewProviders = []PreviewProviderConfig{{
		Name: "user-json", Extensions: []string{"pdf"}, Command: "user-preview",
	}}
	path := filepath.Join("..", "..", "config", "init.lua")
	if err := applyLuaConfig(cfg, path); err != nil {
		t.Fatalf("load bundled Lua config: %v", err)
	}
	if len(cfg.PreviewProviders) != 1 || cfg.PreviewProviders[0].Name != "user-json" {
		t.Fatalf("Windows starter erased JSON preview providers: %#v", cfg.PreviewProviders)
	}
}

func TestBundledLuaThemeModulesLoad(t *testing.T) {
	themes, err := filepath.Glob(filepath.Join("..", "..", "config", "themes", "*.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if len(themes) < 2 {
		t.Fatalf("found %d bundled themes, want multiple choices", len(themes))
	}
	for _, themePath := range themes {
		name := strings.TrimSuffix(filepath.Base(themePath), ".lua")
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			themeDir := filepath.Join(dir, "themes")
			if err := os.MkdirAll(themeDir, 0o755); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(themePath)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(themeDir, filepath.Base(themePath)), data, 0o600); err != nil {
				t.Fatal(err)
			}
			initPath := filepath.Join(dir, "init.lua")
			body := "return { theme_pack = require(\"themes." + name + "\") }"
			if err := os.WriteFile(initPath, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := Default()
			if err := applyLuaConfig(cfg, initPath); err != nil {
				t.Fatalf("load bundled palette: %v", err)
			}
			if cfg.ThemePack.Background == "" || cfg.ThemePack.Foreground == "" {
				t.Fatalf("palette is missing base colors: %#v", cfg.ThemePack)
			}
		})
	}
}

func TestBundledLuaProfilesLoadAndValidate(t *testing.T) {
	profiles, err := filepath.Glob(filepath.Join("..", "..", "config", "profiles", "*.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 4 {
		t.Fatalf("found %d bundled profiles, want 4", len(profiles))
	}
	for _, profilePath := range profiles {
		name := strings.TrimSuffix(filepath.Base(profilePath), ".lua")
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for _, moduleDir := range []string{"profiles", "themes"} {
				targetDir := filepath.Join(dir, moduleDir)
				if err := os.MkdirAll(targetDir, 0o755); err != nil {
					t.Fatal(err)
				}
				modules, err := filepath.Glob(filepath.Join("..", "..", "config", moduleDir, "*.lua"))
				if err != nil {
					t.Fatal(err)
				}
				for _, module := range modules {
					data, err := os.ReadFile(module)
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(targetDir, filepath.Base(module)), data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			configPath := filepath.Join(dir, "config.json")
			if err := os.WriteFile(configPath, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			initPath := filepath.Join(dir, "init.lua")
			starter, err := os.ReadFile(filepath.Join("..", "..", "config", "init.lua"))
			if err != nil {
				t.Fatal(err)
			}
			body := strings.Replace(string(starter), "local selected_profile = nil", "local selected_profile = \""+name+"\"", 1)
			if body == string(starter) {
				t.Fatal("Lua starter is missing the profile selector")
			}
			if err := os.WriteFile(initPath, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadWithKeymap(configPath)
			if err != nil {
				t.Fatalf("load and validate bundled profile: %v", err)
			}
			cfg, err = LoadProfile(configPath, name)
			if err != nil {
				t.Fatalf("apply bundled profile over the active config: %v", err)
			}
			if cfg.ThemePack.Background == "" || cfg.ThemePack.Foreground == "" {
				t.Fatalf("profile %q is missing base theme colors: %#v", name, cfg.ThemePack)
			}
			switch name {
			case "compact":
				if !cfg.MinimalChrome || cfg.BorderStyle != "rounded" {
					t.Fatalf("compact profile settings = minimal_chrome:%v border_style:%q", cfg.MinimalChrome, cfg.BorderStyle)
				}
			case "developer":
				if cfg.BorderStyle != "double" || cfg.CommandAliases["gst"] != "gs" {
					t.Fatalf("developer profile settings = border_style:%q aliases:%#v", cfg.BorderStyle, cfg.CommandAliases)
				}
			case "light":
				if cfg.ThemePack.Background != "#eff1f5" || cfg.ThemePack.Purple != "#8839ef" || cfg.NoIcons || cfg.BorderStyle != "rounded" {
					t.Fatalf("light profile settings = background:%q purple:%q no_icons:%v border_style:%q", cfg.ThemePack.Background, cfg.ThemePack.Purple, cfg.NoIcons, cfg.BorderStyle)
				}
			case "plain":
				if !cfg.NoIcons || cfg.BorderStyle != "ascii" {
					t.Fatalf("plain profile settings = no_icons:%v border_style:%q", cfg.NoIcons, cfg.BorderStyle)
				}
			default:
				t.Fatalf("unexpected bundled profile %q", name)
			}
		})
	}
}

func TestLuaProfileNamesAreSortedAndProfileOverlayIsValidated(t *testing.T) {
	dir := t.TempDir()
	for _, subdir := range []string{"profiles", "themes"} {
		if err := os.MkdirAll(filepath.Join(dir, subdir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(`return { show_preview = false }`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"zeta.lua":    `return { minimal_chrome = true }`,
		"alpha.lua":   `return { border_style = "ascii" }`,
		"ignored.txt": "not Lua",
		"nested":      "directory",
	} {
		path := filepath.Join(dir, "profiles", name)
		if name == "nested" {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names, err := LuaProfileNames(filepath.Join(dir, "config.json"))
	if err != nil || !reflect.DeepEqual(names, []string{"alpha", "zeta"}) {
		t.Fatalf("LuaProfileNames = %v, %v; want [alpha zeta]", names, err)
	}
	cfg, err := LoadProfile(filepath.Join(dir, "config.json"), "zeta")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ShowPreview || !cfg.MinimalChrome {
		t.Fatalf("profile overlay did not retain user settings and apply the preset: preview=%v minimal=%v", cfg.ShowPreview, cfg.MinimalChrome)
	}
	for _, invalid := range []string{"../zeta", "missing", "alpha.lua"} {
		if _, err := LoadProfile(filepath.Join(dir, "config.json"), invalid); err == nil {
			t.Errorf("LoadProfile(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestLoadThemeAppliesInstalledPaletteWithoutDroppingOtherSettings(t *testing.T) {
	dir := t.TempDir()
	themesDir := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initPath := filepath.Join(dir, "init.lua")
	if err := os.WriteFile(initPath, []byte(`return { show_preview = false, theme_pack = { yellow = "#abcdef" } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "tokyo-night.lua"), []byte(`return { background = "#101010", purple = "#123456" }`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "other.lua"), []byte(`return {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := LuaThemeNames(configPath)
	if err != nil || !reflect.DeepEqual(names, []string{"other", "tokyo-night"}) {
		t.Fatalf("LuaThemeNames = %v, %v", names, err)
	}
	cfg, err := LoadTheme(configPath, "tokyo-night")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ShowPreview || cfg.ThemePack.Background != "#101010" || cfg.ThemePack.Purple != "#123456" || cfg.ThemePack.Yellow != "#abcdef" {
		t.Fatalf("theme overlay = preview:%v palette:%+v", cfg.ShowPreview, cfg.ThemePack)
	}
	for _, invalid := range []string{"../tokyo-night", "missing"} {
		if _, err := LoadTheme(configPath, invalid); err == nil {
			t.Errorf("LoadTheme(%q) unexpectedly succeeded", invalid)
		}
	}
}

func TestLuaConfigLoadsCommandAliases(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	initPath := filepath.Join(dir, "init.lua")
	if err := os.WriteFile(initPath, []byte(`return { command_aliases = { gst = "gs", croot = "cd ~/src" } }`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadWithKeymap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CommandAliases["gst"] != "gs" || cfg.CommandAliases["croot"] != "cd ~/src" {
		t.Fatalf("Lua command aliases = %#v", cfg.CommandAliases)
	}
}

func TestLuaConfigLoadsAndValidatesOpeners(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	initPath := filepath.Join(dir, "init.lua")
	body := `return { openers = {
  { extensions = { "pdf", "tar.gz" }, command = "zathura", args = { "--", "{file}" } },
  { names = { "README.md" }, command = "nvim" },
} }`
	if err := os.WriteFile(initPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadWithKeymap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Openers) != 2 || cfg.Openers[0].Command != "zathura" || cfg.Openers[0].Args[1] != "{file}" || cfg.Openers[1].Names[0] != "README.md" {
		t.Fatalf("Lua openers = %#v", cfg.Openers)
	}
	for name, invalid := range map[string]string{
		"missing matcher":   `return { openers = { { command = "xdg-open" } } }`,
		"missing command":   `return { openers = { { extensions = { "pdf" }, command = " " } } }`,
		"invalid extension": `return { openers = { { extensions = { "../pdf" }, command = "xdg-open" } } }`,
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(initPath, []byte(invalid), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadWithKeymap(configPath); err == nil {
				t.Fatal("invalid opener config unexpectedly loaded")
			}
		})
	}
}

func TestSaveExtensionsPersistsOpeners(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	path := filepath.Join(dir, "extensions.json")
	cfg := Default()
	cfg.Openers = []OpenerConfig{{Extensions: []string{"pdf"}, Command: "zathura", Args: []string{"{file}"}}}
	if err := cfg.SaveExtensions(path); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadWithKeymap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Openers) != 1 || reloaded.Openers[0].Command != "zathura" {
		t.Fatalf("saved openers = %#v", reloaded.Openers)
	}
}

func TestCommandAliasValidation(t *testing.T) {
	for name, aliases := range map[string]map[string]string{
		"invalid name":      {"git status": "gs"},
		"empty command":     {"gst": "  "},
		"oversized command": {"gst": strings.Repeat("x", 2049)},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateCommandAliases(aliases); err == nil {
				t.Fatalf("validateCommandAliases(%#v) succeeded", aliases)
			}
		})
	}
}

func TestSaveSettingsPersistsLayoutRatios(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.Layout = LayoutConfig{Parent: 1, Current: 7, Preview: 2}
	if err := cfg.SaveSettings(path); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Layout != cfg.Layout {
		t.Fatalf("saved layout = %#v, want %#v", reloaded.Layout, cfg.Layout)
	}
}

func TestSaveSettingsPreservesCommandAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.CommandAliases = map[string]string{"gst": "gs"}
	if err := cfg.SaveSettings(path); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.CommandAliases["gst"] != "gs" {
		t.Fatalf("saved command aliases = %#v", reloaded.CommandAliases)
	}
}

func TestLuaConfigRejectsUnknownFieldsAndInvalidArrays(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{name: "unknown setting", body: `return { keymap = { downn = {"j"} } }`, want: `unknown field "downn"`},
		{name: "sparse keymap", body: `return { keymap = { down = {[2] = "j"} } }`, want: "gaps"},
		{name: "wrong type", body: `return { show_preview_text = "yes" }`, want: "must be a boolean"},
		{name: "missing return", body: `local settings = {}`, want: "expected the file to return a table"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			configPath := filepath.Join(dir, "config.json")
			if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(test.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := LoadOrDefault(configPath)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("LoadOrDefault error = %v, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestLuaConfigExecutionHasTimeout(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte("while true do end"), 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	_, err := LoadOrDefault(configPath)
	if err == nil || !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Fatalf("LoadOrDefault error = %v, want Lua execution timeout", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("Lua config timeout took %s", elapsed)
	}
}

func mustHomeDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestLoadOrDefaultBootstrapsFromSectionFiles(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	keymapPath := filepath.Join(dir, "keymap.json")
	if err := os.WriteFile(keymapPath, []byte(`{"back":["alt+b"]}`), 0o644); err != nil {
		t.Fatalf("write keymap config: %v", err)
	}

	cfg, err := LoadOrDefault(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Keymap.Back) != 1 || cfg.Keymap.Back[0] != "alt+b" {
		t.Fatalf("expected keymap bootstrap from section file, got %#v", cfg.Keymap.Back)
	}
	if cfg.ShowPreviewText != true {
		t.Fatalf("expected default app settings when base file is missing")
	}
}

func TestLoadOrDefaultReportsMalformedOptionalSettings(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	keymapPath := filepath.Join(dir, "keymap.json")
	if err := os.WriteFile(keymapPath, []byte(`{"back":[}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrDefault(configPath); err == nil {
		t.Fatal("malformed keymap settings were silently ignored")
	}
}

func TestSaveSettingsPreservesCustomFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	original := `{"ui_scale":3,"custom":{"enabled":true},"preview_providers":[{"name":"scope","command":"scope.sh"}]}`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	if err := cfg.SaveSettings(path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["custom"] == nil || fields["preview_providers"] == nil || string(fields["ui_scale"]) != "0" {
		t.Fatalf("lost configuration: %s", data)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("permissions changed")
	}
	if err := os.WriteFile(path, []byte("broken json"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cfg.SaveSettings(path); err == nil {
		t.Fatal("overwrote malformed config")
	}
	data, _ = os.ReadFile(path)
	if string(data) != "broken json" {
		t.Fatal("malformed config lost")
	}
}

func TestSortPreferencesRoundTripAndInvalidModeFallsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.SortMode = "time"
	cfg.SortReverse = true
	if err := cfg.SaveSettings(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SortMode != "time" || !loaded.SortReverse {
		t.Fatalf("sort preferences = %q, reverse=%v", loaded.SortMode, loaded.SortReverse)
	}

	if err := os.WriteFile(path, []byte(`{"sort_mode":"typo","sort_reverse":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SortMode != "" || loaded.SortReverse {
		t.Fatalf("invalid sort preference was not reset: %q, reverse=%v", loaded.SortMode, loaded.SortReverse)
	}
}

func TestValidateNormalKeymapRejectsConflictingBindings(t *testing.T) {
	if err := validateNormalKeymap(KeymapConfig{}); err != nil {
		t.Fatalf("default keymap should be conflict-free: %v", err)
	}

	err := validateNormalKeymap(KeymapConfig{CommandMode: []string{"!"}})
	if err == nil || !strings.Contains(err.Error(), "command_mode") || !strings.Contains(err.Error(), "macro_play") {
		t.Fatalf("command/macro conflict error = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{ReloadConfig: []string{"q"}}); err == nil || !strings.Contains(err.Error(), "reload_config") || !strings.Contains(err.Error(), "quit") {
		t.Fatalf("config reload binding conflict error = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{CommandMode: []string{"g"}}); err == nil || !strings.Contains(err.Error(), "built-in g prefix") {
		t.Fatalf("command mode overriding the built-in g sequence = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{CommandMode: []string{"n"}}); err == nil || !strings.Contains(err.Error(), "built-in next search match") {
		t.Fatalf("command mode overriding built-in search navigation = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{NewItem: []string{"a"}, CommandMode: []string{"N"}}); err == nil || !strings.Contains(err.Error(), "built-in previous search match") {
		t.Fatalf("command mode consuming the unbound previous-search key = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{Refresh: []string{"3"}}); err == nil || !strings.Contains(err.Error(), "built-in count prefix") {
		t.Fatalf("refresh consuming a numeric count = %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{ResetZoom: []string{}, Refresh: []string{"0"}}); err == nil || !strings.Contains(err.Error(), "built-in count prefix") {
		t.Fatalf("refresh consuming the zero count prefix = %v", err)
	}

	if err := validateNormalKeymap(KeymapConfig{CommandMode: []string{"!"}, MacroPlay: []string{}}); err != nil {
		t.Fatalf("disabled macro_play should free its default key: %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{Quit: []string{"q"}, Tab: []string{"q"}}); err != nil {
		t.Fatalf("modal-only Tab should be allowed to reuse a normal-mode key: %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{Stage: []string{" ", "space"}}); err != nil {
		t.Fatalf("space aliases within one action should be allowed: %v", err)
	}
	if err := validateNormalKeymap(KeymapConfig{CommandMode: []string{""}}); err == nil {
		t.Fatal("empty key name was accepted; users should use an empty list to disable a binding")
	}
}

func TestValidateFinderKeymapRejectsUnreachableBindings(t *testing.T) {
	if err := validateFinderKeymap(KeymapConfig{}); err != nil {
		t.Fatalf("default finder bindings should be conflict-free: %v", err)
	}
	for _, test := range []struct {
		name string
		keys KeymapConfig
		want string
	}{
		{name: "same direction key", keys: KeymapConfig{FinderUp: []string{"ctrl+n"}}, want: "finder_up and finder_down"},
		{name: "opposite arrow", keys: KeymapConfig{FinderDown: []string{"up"}}, want: "finder_up and finder_down"},
		{name: "tab opposite", keys: KeymapConfig{FinderUp: []string{"tab"}}, want: "finder_up and finder_down"},
		{name: "enter", keys: KeymapConfig{FinderDown: []string{"enter"}}, want: "conflicts with enter"},
		{name: "custom enter", keys: KeymapConfig{Enter: []string{"alt+j"}, FinderDown: []string{"alt+j"}}, want: "conflicts with enter"},
		{name: "clear query", keys: KeymapConfig{FinderUp: []string{"ctrl+u"}}, want: "clear fuzzy query"},
		{name: "empty key name", keys: KeymapConfig{FinderDown: []string{""}}, want: "empty key"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateFinderKeymap(test.keys)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("finder keymap error = %v, want substring %q", err, test.want)
			}
		})
	}
}

func TestLoadWithKeymapRejectsFinderConflictsFromLua(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initLua := `return { keymap = { finder_down = { "enter" } } }`
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(initLua), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWithKeymap(configPath); err == nil || !strings.Contains(err.Error(), "conflicts with enter") {
		t.Fatalf("Lua fuzzy-finder key conflict error = %v, want enter conflict", err)
	}
}

func TestLoadWithKeymapRejectsConflictsFromLuaOverlay(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"first_run_done":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	initLua := `return { keymap = { command_mode = { "!" } } }`
	if err := os.WriteFile(filepath.Join(dir, "init.lua"), []byte(initLua), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWithKeymap(configPath); err == nil || !strings.Contains(err.Error(), "macro_play") {
		t.Fatalf("Lua keymap conflict error = %v, want macro_play conflict", err)
	}
}
