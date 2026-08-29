package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const CurrentVersion = 4

type Config struct {
	Version          int                     `json:"version"`
	ShowPreviewText  bool                    `json:"show_preview_text"`
	QuietMode        bool                    `json:"quiet_mode"`
	NoNoiseMode      bool                    `json:"no_noise_mode"`
	MinimalChrome    bool                    `json:"minimal_chrome"`
	Favourites       []string                `json:"favourites"`
	Keymap           KeymapConfig            `json:"keymap"`
	GlobalMarks      map[string]MarkConfig   `json:"global_marks"`
	FileOps          FileOpsConfig           `json:"file_ops"`
	Hooks            []HookConfig            `json:"hooks,omitempty"`
	PreviewProviders []PreviewProviderConfig `json:"preview_providers,omitempty"`
	ThemePack        ThemePackConfig         `json:"theme_pack,omitempty"`
	IconPack         IconPackConfig          `json:"icon_pack,omitempty"`
	HookTimeoutMS    int                     `json:"hook_timeout_ms,omitempty"`
	UIScale          int                     `json:"ui_scale,omitempty"`
	FirstRunDone     bool                    `json:"first_run_done"`
}

type HookConfig struct {
	Event      string `json:"event"`
	Command    string `json:"command"`
	TimeoutMS  int    `json:"timeout_ms,omitempty"`
	WorkingDir string `json:"working_dir,omitempty"`
}

type PreviewProviderConfig struct {
	Name       string   `json:"name"`
	Extensions []string `json:"extensions,omitempty"`
	Names      []string `json:"names,omitempty"`
	Command    string   `json:"command"`
	TimeoutMS  int      `json:"timeout_ms,omitempty"`
}

type ThemePackConfig struct {
	Background     string `json:"background,omitempty"`
	Foreground     string `json:"foreground,omitempty"`
	Comment        string `json:"comment,omitempty"`
	Cyan           string `json:"cyan,omitempty"`
	Green          string `json:"green,omitempty"`
	Orange         string `json:"orange,omitempty"`
	Pink           string `json:"pink,omitempty"`
	Purple         string `json:"purple,omitempty"`
	Red            string `json:"red,omitempty"`
	Yellow         string `json:"yellow,omitempty"`
	SubtleLight    string `json:"subtle_light,omitempty"`
	SubtleDark     string `json:"subtle_dark,omitempty"`
	HighlightLight string `json:"highlight_light,omitempty"`
	HighlightDark  string `json:"highlight_dark,omitempty"`
	SelectionLight string `json:"selection_light,omitempty"`
	SelectionDark  string `json:"selection_dark,omitempty"`
	SpecialLight   string `json:"special_light,omitempty"`
	SpecialDark    string `json:"special_dark,omitempty"`
	TextLight      string `json:"text_light,omitempty"`
	TextDark       string `json:"text_dark,omitempty"`
	GitModified    string `json:"git_modified,omitempty"`
	GitUntracked   string `json:"git_untracked,omitempty"`
	GitAdded       string `json:"git_added,omitempty"`
	GitDeleted     string `json:"git_deleted,omitempty"`
	GitIgnored     string `json:"git_ignored,omitempty"`
	GitSymlink     string `json:"git_symlink,omitempty"`
	GitStaged      string `json:"git_staged,omitempty"`
}

type IconPackConfig struct {
	Folder string            `json:"folder,omitempty"`
	File   string            `json:"file,omitempty"`
	Names  map[string]string `json:"names,omitempty"`
	Exts   map[string]string `json:"exts,omitempty"`
}

type FileOpsConfig struct {
	ConflictPolicy string `json:"conflict_policy"`
	DryRun         bool   `json:"dry_run"`
	BufferSize     int    `json:"buffer_size"`
	Workers        int    `json:"workers"`
	RetryLimit     int    `json:"retry_limit"`
	Resume         bool   `json:"resume"`
}

type KeymapConfig struct {
	Up           []string `json:"up"`
	Down         []string `json:"down"`
	Left         []string `json:"left"`
	Right        []string `json:"right"`
	Enter        []string `json:"enter"`
	CommandMode  []string `json:"command_mode"`
	SearchMode   []string `json:"search_mode"`
	Quit         []string `json:"quit"`
	Esc          []string `json:"esc"`
	Tab          []string `json:"tab"`
	Backspace    []string `json:"backspace"`
	Preview      []string `json:"preview"`
	Stage        []string `json:"stage"`
	Paste        []string `json:"paste"`
	NewItem      []string `json:"new_item"`
	JobQueue     []string `json:"job_queue"`
	ToggleFavs   []string `json:"toggle_favs"`
	MarkFav      []string `json:"mark_fav"`
	Mounts       []string `json:"mounts"`
	ClearStaged  []string `json:"clear_staged"`
	OpenExternal []string `json:"open_external"`
	GitConflicts []string `json:"git_conflicts"`
	Help         []string `json:"help"`
	Repeat       []string `json:"repeat"`
	Back         []string `json:"back"`
	Forward      []string `json:"forward"`
	Leader       []string `json:"leader"`
	Palette      []string `json:"palette"`      // Command palette keybind
	MacroRecord  []string `json:"macro_record"` // Start macro recording
	MacroPlay    []string `json:"macro_play"`   // Play macro keybind
	ZoomIn       []string `json:"zoom_in"`
	ZoomOut      []string `json:"zoom_out"`
	ResetZoom    []string `json:"reset_zoom"`
}

type MarkConfig struct {
	Path   string `json:"path"`
	Cursor int    `json:"cursor"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	cfg.migrate()
	cfg.normalize()
	return &cfg, nil
}

func LoadWithKeymap(path string) (*Config, error) {
	cfg, err := Load(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		cfg = Default()
	}
	_ = loadOptionalJSON(siblingPath(path, "keymap.json"), &cfg.Keymap)
	_ = loadOptionalJSON(siblingPath(path, "fileops.json"), &cfg.FileOps)
	_ = loadOptionalJSON(siblingPath(path, "theme.json"), &cfg.ThemePack)
	_ = loadOptionalJSON(siblingPath(path, "icons.json"), &cfg.IconPack)
	_ = loadOptionalJSON(siblingPath(path, "extensions.json"), &extensionSection{Hooks: &cfg.Hooks, PreviewProviders: &cfg.PreviewProviders, HookTimeoutMS: &cfg.HookTimeoutMS})
	return cfg, nil
}

func Default() *Config {
	cfg := &Config{
		Version:         CurrentVersion,
		ShowPreviewText: true,
		GlobalMarks:     make(map[string]MarkConfig),
	}
	cfg.normalize()
	return cfg
}

func LoadOrDefault(path string) *Config {
	cfg, err := LoadWithKeymap(path)
	if err != nil {
		return Default()
	}
	return cfg
}

func (c *Config) migrate() {
	if c.Version == 0 {
		c.Version = 1
	}
	if c.Version < CurrentVersion {
		// Reserved for future migrations.
		c.Version = CurrentVersion
	}
}

func (c *Config) normalize() {
	if c.Version <= 0 {
		c.Version = CurrentVersion
	}
	if c.Version < CurrentVersion {
		c.Version = CurrentVersion
	}
	if c.GlobalMarks == nil {
		c.GlobalMarks = make(map[string]MarkConfig)
	}
	if c.Hooks == nil {
		c.Hooks = []HookConfig{}
	}
	if c.PreviewProviders == nil {
		c.PreviewProviders = []PreviewProviderConfig{}
	}
	if c.IconPack.Names == nil {
		c.IconPack.Names = make(map[string]string)
	}
	if c.IconPack.Exts == nil {
		c.IconPack.Exts = make(map[string]string)
	}
	for i, fav := range c.Favourites {
		c.Favourites[i] = expandPath(fav)
	}
	if c.FileOps.ConflictPolicy == "" {
		c.FileOps.ConflictPolicy = "overwrite"
	}
	if c.FileOps.BufferSize <= 0 {
		c.FileOps.BufferSize = 256 * 1024
	}
	if c.FileOps.Workers <= 0 {
		c.FileOps.Workers = 2
	}
	if c.FileOps.RetryLimit <= 0 {
		c.FileOps.RetryLimit = 2
	}
}

type extensionSection struct {
	Hooks            *[]HookConfig            `json:"hooks,omitempty"`
	PreviewProviders *[]PreviewProviderConfig `json:"preview_providers,omitempty"`
	HookTimeoutMS    *int                     `json:"hook_timeout_ms,omitempty"`
}

func loadOptionalJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func expandPath(value string) string {
	if value == "" {
		return value
	}
	expanded := os.ExpandEnv(value)
	if strings.HasPrefix(expanded, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			if expanded == "~" {
				expanded = home
			} else if strings.HasPrefix(expanded, "~/") {
				expanded = filepath.Join(home, expanded[2:])
			}
		}
	}
	return expanded
}

func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "ofiles", "config.json"), nil
}

func siblingPath(path, name string) string {
	if path == "" {
		return name
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return filepath.Join(path, name)
	}
	return filepath.Join(filepath.Dir(path), name)
}

func (c *Config) SaveSettings(path string) error {
	return saveJSON(path, struct {
		Version         int                   `json:"version"`
		ShowPreviewText bool                  `json:"show_preview_text"`
		QuietMode       bool                  `json:"quiet_mode"`
		NoNoiseMode     bool                  `json:"no_noise_mode"`
		MinimalChrome   bool                  `json:"minimal_chrome"`
		Favourites      []string              `json:"favourites"`
		GlobalMarks     map[string]MarkConfig `json:"global_marks"`
		UIScale         int                   `json:"ui_scale,omitempty"`
		FirstRunDone    bool                  `json:"first_run_done"`
	}{
		Version:         CurrentVersion,
		ShowPreviewText: c.ShowPreviewText,
		QuietMode:       c.QuietMode,
		NoNoiseMode:     c.NoNoiseMode,
		MinimalChrome:   c.MinimalChrome,
		Favourites:      c.Favourites,
		GlobalMarks:     c.GlobalMarks,
		UIScale:         c.UIScale,
		FirstRunDone:    c.FirstRunDone,
	})
}

func (c *Config) SaveKeymap(path string) error {
	return saveJSON(path, c.Keymap)
}

func (c *Config) SaveFileOps(path string) error {
	return saveJSON(path, c.FileOps)
}

func (c *Config) SaveThemePack(path string) error {
	return saveJSON(path, c.ThemePack)
}

func (c *Config) SaveIconPack(path string) error {
	return saveJSON(path, c.IconPack)
}

func (c *Config) SaveExtensions(path string) error {
	return saveJSON(path, extensionSection{
		Hooks:            &c.Hooks,
		PreviewProviders: &c.PreviewProviders,
		HookTimeoutMS:    &c.HookTimeoutMS,
	})
}

func saveJSON(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (c *Config) Save(path string) error {
	c.Version = CurrentVersion
	c.normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (c *Config) String() string {
	return fmt.Sprintf("Config(v=%d)", c.Version)
}
