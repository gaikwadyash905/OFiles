package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const CurrentVersion = 4

type Config struct {
	Version          int                     `json:"version"`
	ShowPreviewText  bool                    `json:"show_preview_text"`
	ShowPreview      bool                    `json:"show_preview,omitempty"`
	QuietMode        bool                    `json:"quiet_mode"`
	NoNoiseMode      bool                    `json:"no_noise_mode"`
	MinimalChrome    bool                    `json:"minimal_chrome"`
	Favourites       []string                `json:"favourites"`
	Keymap           KeymapConfig            `json:"keymap"`
	GlobalMarks      map[string]MarkConfig   `json:"global_marks"`
	FileOps          FileOpsConfig           `json:"file_ops"`
	Hooks            []HookConfig            `json:"hooks,omitempty"`
	PreviewProviders []PreviewProviderConfig `json:"preview_providers,omitempty"`
	Openers          []OpenerConfig          `json:"openers,omitempty"`
	CommandAliases   map[string]string       `json:"command_aliases,omitempty"`
	ThemePack        ThemePackConfig         `json:"theme_pack,omitempty"`
	IconPack         IconPackConfig          `json:"icon_pack,omitempty"`
	Layout           LayoutConfig            `json:"layout,omitempty"`
	BorderStyle      string                  `json:"border_style,omitempty"`
	HookTimeoutMS    int                     `json:"hook_timeout_ms,omitempty"`
	UIScale          int                     `json:"ui_scale"`
	SortMode         string                  `json:"sort_mode,omitempty"`
	SortReverse      bool                    `json:"sort_reverse,omitempty"`
	ShowHidden       bool                    `json:"show_hidden,omitempty"`
	ShowSizes        bool                    `json:"show_sizes,omitempty"`
	NoIcons          bool                    `json:"no_icons,omitempty"`
	FirstRunDone     bool                    `json:"first_run_done"`
}

func (c *Config) UnmarshalJSON(data []byte) error {
	type plainConfig Config
	var decoded plainConfig
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, present := fields["show_preview_text"]; !present {
		decoded.ShowPreviewText = true
	}
	*c = Config(decoded)
	return nil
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

// OpenerConfig maps exact names or filename extensions to a direct executable.
// The file path is passed as one argument, never through a shell.
type OpenerConfig struct {
	Names      []string `json:"names,omitempty"`
	Extensions []string `json:"extensions,omitempty"`
	Command    string   `json:"command"`
	Args       []string `json:"args,omitempty"`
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

type LayoutConfig struct {
	Parent  int `json:"parent"`
	Current int `json:"current"`
	Preview int `json:"preview"`
}

type FileOpsConfig struct {
	ConflictPolicy string `json:"conflict_policy"`
	DryRun         bool   `json:"dry_run"`
	BufferSize     int    `json:"buffer_size"`
	Workers        int    `json:"workers"`
	RetryLimit     int    `json:"retry_limit"`
	Resume         bool   `json:"resume"`
	retryLimitSet  bool
}

func (c *FileOpsConfig) UnmarshalJSON(data []byte) error {
	type plainFileOpsConfig FileOpsConfig
	decoded := plainFileOpsConfig(*c)
	if err := decodeStrictJSON(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*c = FileOpsConfig(decoded)
	if _, ok := fields["retry_limit"]; ok {
		c.retryLimitSet = true
	}
	return nil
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
	ToggleSizes  []string `json:"toggle_sizes"`
	PreviewDown  []string `json:"preview_down"`
	PreviewUp    []string `json:"preview_up"`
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
	Undo         []string `json:"undo"`
	Back         []string `json:"back"`
	Forward      []string `json:"forward"`
	Leader       []string `json:"leader"`
	Palette      []string `json:"palette"`      // Command palette keybind
	Find         []string `json:"find"`         // Recursive path finder
	FinderUp     []string `json:"finder_up"`    // Move selection up in fuzzy finders
	FinderDown   []string `json:"finder_down"`  // Move selection down in fuzzy finders
	MacroRecord  []string `json:"macro_record"` // Start macro recording
	MacroPlay    []string `json:"macro_play"`   // Play macro keybind
	ZoomIn       []string `json:"zoom_in"`
	ZoomOut      []string `json:"zoom_out"`
	ResetZoom    []string `json:"reset_zoom"`
	Refresh      []string `json:"refresh"`
	ReloadConfig []string `json:"reload_config"`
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

	var metadata struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, err
	}
	var cfg Config
	if metadata.Version > CurrentVersion {
		return nil, fmt.Errorf("config version %d is newer than supported version %d", metadata.Version, CurrentVersion)
	}
	if err := decodeStrictJSON(data, &cfg); err != nil {
		return nil, err
	}
	if err := validateBorderStyle(cfg.BorderStyle); err != nil {
		return nil, err
	}
	cfg.migrate()
	cfg.normalize()
	if err := validateCommandAliases(cfg.CommandAliases); err != nil {
		return nil, err
	}
	if err := validateOpeners(cfg.Openers); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func validateOpeners(openers []OpenerConfig) error {
	for index, opener := range openers {
		prefix := fmt.Sprintf("openers[%d]", index)
		if strings.TrimSpace(opener.Command) == "" || strings.ContainsRune(opener.Command, '\x00') {
			return fmt.Errorf("%s.command must be a non-empty executable name", prefix)
		}
		if len(opener.Names) == 0 && len(opener.Extensions) == 0 {
			return fmt.Errorf("%s must define at least one name or extension", prefix)
		}
		for _, name := range opener.Names {
			if name == "" || name == "." || name == ".." || strings.ContainsRune(name, '\x00') || strings.ContainsAny(name, `/\\`) {
				return fmt.Errorf("%s.names contains invalid filename %q", prefix, name)
			}
		}
		for _, extension := range opener.Extensions {
			extension = strings.TrimPrefix(strings.TrimSpace(extension), ".")
			if extension == "" || strings.ContainsRune(extension, '\x00') || strings.ContainsAny(extension, `/\\`) {
				return fmt.Errorf("%s.extensions contains invalid extension %q", prefix, extension)
			}
		}
		for _, arg := range opener.Args {
			if strings.ContainsRune(arg, '\x00') {
				return fmt.Errorf("%s.args contains a NUL byte", prefix)
			}
		}
	}
	return nil
}

func validateBorderStyle(style string) error {
	switch style {
	case "", "rounded", "normal", "thick", "double", "ascii":
		return nil
	default:
		return fmt.Errorf("border_style must be rounded, normal, thick, double, or ascii (got %q)", style)
	}
}

func LoadWithKeymap(path string) (*Config, error) {
	cfg, err := Load(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("load config %q: %w", path, err)
		}
		cfg = Default()
	}
	sections := []struct {
		name   string
		file   string
		target any
	}{
		{name: "keymap", file: "keymap.json", target: &cfg.Keymap},
		{name: "file operations", file: "fileops.json", target: &cfg.FileOps},
		{name: "theme", file: "theme.json", target: &cfg.ThemePack},
		{name: "icons", file: "icons.json", target: &cfg.IconPack},
		{name: "extensions", file: "extensions.json", target: &extensionSection{Hooks: &cfg.Hooks, PreviewProviders: &cfg.PreviewProviders, Openers: &cfg.Openers, HookTimeoutMS: &cfg.HookTimeoutMS}},
	}
	for _, section := range sections {
		sectionPath := siblingPath(path, section.file)
		if err := loadOptionalJSON(sectionPath, section.target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("load %s settings %q: %w", section.name, sectionPath, err)
		}
	}
	savedState, err := loadBrowsingState(path)
	if err != nil {
		return nil, err
	}
	savedState.applyView(cfg)
	luaPath := luaConfigPath(path)
	if err := applyLuaConfig(cfg, luaPath); err != nil {
		return nil, err
	}
	savedState.applyNavigation(cfg)
	cfg.normalize()
	if err := validateCommandAliases(cfg.CommandAliases); err != nil {
		return nil, err
	}
	if err := validateOpeners(cfg.Openers); err != nil {
		return nil, err
	}
	if err := validateNormalKeymap(cfg.Keymap); err != nil {
		return nil, err
	}
	if err := validateFinderKeymap(cfg.Keymap); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadProfile applies a named Lua profile over the active JSON/Lua settings.
// Profile modules are loaded from the config directory and are not persisted.
func LoadProfile(path, name string) (*Config, error) {
	if !validLuaProfileName(name) {
		return nil, fmt.Errorf("invalid profile name %q", name)
	}
	cfg, err := LoadWithKeymap(path)
	if err != nil {
		return nil, err
	}
	moduleRoot := filepath.Dir(luaConfigPath(path))
	profilePath := filepath.Join(moduleRoot, "profiles", name+".lua")
	if _, err := os.Stat(profilePath); err != nil {
		return nil, fmt.Errorf("profile %q is not installed at %q: %w", name, profilePath, err)
	}
	if err := applyLuaFile(cfg, profilePath, moduleRoot); err != nil {
		return nil, fmt.Errorf("load profile %q: %w", name, err)
	}
	cfg.normalize()
	if err := validateCommandAliases(cfg.CommandAliases); err != nil {
		return nil, err
	}
	if err := validateOpeners(cfg.Openers); err != nil {
		return nil, err
	}
	if err := validateNormalKeymap(cfg.Keymap); err != nil {
		return nil, err
	}
	if err := validateFinderKeymap(cfg.Keymap); err != nil {
		return nil, err
	}
	return cfg, nil
}

// LoadTheme applies an installed Lua palette over the active JSON/Lua config.
// The selected palette is returned for the session and is not persisted.
func LoadTheme(path, name string) (*Config, error) {
	if !validLuaProfileName(name) {
		return nil, fmt.Errorf("invalid theme name %q", name)
	}
	cfg, err := LoadWithKeymap(path)
	if err != nil {
		return nil, err
	}
	moduleRoot := filepath.Dir(luaConfigPath(path))
	themePath := filepath.Join(moduleRoot, "themes", name+".lua")
	if _, err := os.Stat(themePath); err != nil {
		return nil, fmt.Errorf("theme %q is not installed at %q: %w", name, themePath, err)
	}
	file, err := os.CreateTemp("", "ofiles-theme-*.lua")
	if err != nil {
		return nil, fmt.Errorf("prepare theme %q: %w", name, err)
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return nil, err
	}
	_, writeErr := fmt.Fprintf(file, "return { theme_pack = require(%q) }\n", "themes."+name)
	closeErr := file.Close()
	if writeErr != nil {
		return nil, writeErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := applyLuaFile(cfg, file.Name(), moduleRoot); err != nil {
		return nil, fmt.Errorf("load theme %q: %w", name, err)
	}
	return cfg, nil
}

// LuaProfileNames lists installed Lua profiles in stable filename order.
func LuaProfileNames(path string) ([]string, error) {
	return luaModuleNames(path, "profiles")
}

// LuaThemeNames lists installed Lua palettes in stable filename order.
func LuaThemeNames(path string) ([]string, error) {
	return luaModuleNames(path, "themes")
}

func luaModuleNames(path, directory string) ([]string, error) {
	moduleRoot := filepath.Dir(luaConfigPath(path))
	entries, err := os.ReadDir(filepath.Join(moduleRoot, directory))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".lua" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".lua")
		if validLuaProfileName(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func validLuaProfileName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func validateFinderKeymap(keymap KeymapConfig) error {
	up := keymap.FinderUp
	if up == nil {
		up = []string{"ctrl+p"}
	}
	down := keymap.FinderDown
	if down == nil {
		down = []string{"ctrl+n"}
	}

	reserved := map[string]string{}
	for _, binding := range []struct {
		name string
		keys []string
		def  []string
	}{
		{"enter", keymap.Enter, []string{"enter"}},
		{"esc", keymap.Esc, []string{"esc"}},
		{"backspace", keymap.Backspace, []string{"backspace"}},
	} {
		keys := binding.keys
		if keys == nil {
			keys = binding.def
		}
		for _, key := range keys {
			reserved[key] = binding.name
		}
	}
	reserved["ctrl+u"] = "clear fuzzy query"
	for _, binding := range []struct {
		name string
		keys []string
	}{{"finder_up", up}, {"finder_down", down}} {
		for _, key := range binding.keys {
			if key == "" {
				return fmt.Errorf("keymap %s contains an empty key; use an empty list to disable it", binding.name)
			}
			if action, exists := reserved[key]; exists {
				return fmt.Errorf("keymap %s binding %q conflicts with %s in the fuzzy finder", binding.name, key, action)
			}
		}
	}

	upMoves := append(append([]string(nil), up...), "up", "shift+tab")
	downMoves := append(append([]string(nil), down...), "down", "tab")
	downSet := make(map[string]struct{}, len(downMoves))
	for _, key := range downMoves {
		downSet[key] = struct{}{}
	}
	for _, key := range upMoves {
		if _, conflict := downSet[key]; conflict {
			return fmt.Errorf("keymap finder_up and finder_down conflict on %q in the fuzzy finder", key)
		}
	}
	return nil
}

func validateCommandAliases(aliases map[string]string) error {
	if len(aliases) > 128 {
		return errors.New("command_aliases may contain at most 128 entries")
	}
	for name, command := range aliases {
		if len(name) == 0 || len(name) > 40 || name[0] < 'a' || name[0] > 'z' {
			return fmt.Errorf("command alias %q must start with a lowercase letter and be at most 40 characters", name)
		}
		for _, char := range name[1:] {
			if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' && char != '_' {
				return fmt.Errorf("command alias %q may contain only lowercase letters, digits, '-' and '_'", name)
			}
		}
		if strings.TrimSpace(command) == "" || len(command) > 2048 {
			return fmt.Errorf("command alias %q must have a command between 1 and 2048 bytes", name)
		}
	}
	return nil
}

// validateNormalKeymap catches bindings that compete in the normal browser
// mode. Modal-only bindings such as Tab and Backspace are intentionally left
// out because they are handled in different modes.
func validateNormalKeymap(keymap KeymapConfig) error {
	type binding struct {
		name     string
		keys     []string
		defaults []string
	}
	bindings := []binding{
		{"up", keymap.Up, []string{"k", "up"}},
		{"down", keymap.Down, []string{"j", "down"}},
		{"left", keymap.Left, []string{"h", "left"}},
		{"right", keymap.Right, []string{"l", "right"}},
		{"enter", keymap.Enter, []string{"enter"}},
		{"command_mode", keymap.CommandMode, []string{":"}},
		{"search_mode", keymap.SearchMode, []string{"/"}},
		{"quit", keymap.Quit, []string{"q", "ctrl+c"}},
		{"esc", keymap.Esc, []string{"esc"}},
		{"preview", keymap.Preview, []string{"P"}},
		{"toggle_sizes", keymap.ToggleSizes, []string{"f6"}},
		{"preview_down", keymap.PreviewDown, []string{"ctrl+e"}},
		{"preview_up", keymap.PreviewUp, []string{"ctrl+y"}},
		{"stage", keymap.Stage, []string{" ", "space"}},
		{"paste", keymap.Paste, []string{"p"}},
		{"new_item", keymap.NewItem, []string{"a", "N"}},
		{"job_queue", keymap.JobQueue, []string{"ctrl+j"}},
		{"toggle_favs", keymap.ToggleFavs, []string{"F"}},
		{"mark_fav", keymap.MarkFav, []string{"m"}},
		{"mounts", keymap.Mounts, nil},
		{"clear_staged", keymap.ClearStaged, []string{"D"}},
		{"open_external", keymap.OpenExternal, []string{"o"}},
		{"git_conflicts", keymap.GitConflicts, []string{"C"}},
		{"help", keymap.Help, []string{"?"}},
		{"repeat", keymap.Repeat, []string{"."}},
		{"undo", keymap.Undo, []string{"u"}},
		{"back", keymap.Back, []string{"ctrl+o", "alt+left"}},
		{"forward", keymap.Forward, []string{"ctrl+i", "alt+right"}},
		{"leader", keymap.Leader, []string{","}},
		{"palette", keymap.Palette, []string{"ctrl+p"}},
		{"find", keymap.Find, []string{"f", "ctrl+t"}},
		{"macro_record", keymap.MacroRecord, []string{"@"}},
		{"macro_play", keymap.MacroPlay, []string{"!"}},
		{"zoom_in", keymap.ZoomIn, []string{"ctrl+=", "+"}},
		{"zoom_out", keymap.ZoomOut, []string{"ctrl+-", "-"}},
		{"reset_zoom", keymap.ResetZoom, []string{"ctrl+0", "0"}},
		{"refresh", keymap.Refresh, []string{"ctrl+r"}},
		{"reload_config", keymap.ReloadConfig, []string{"f5"}},
		{"built-in g prefix", nil, []string{"g"}},
		{"built-in y prefix", nil, []string{"y"}},
		{"built-in d prefix", nil, []string{"d"}},
		{"built-in c prefix", nil, []string{"c"}},
		{"built-in z prefix", nil, []string{"z"}},
		{"built-in s prefix", nil, []string{"s"}},
		{"built-in G jump", nil, []string{"G"}},
		{"built-in H jump", nil, []string{"H"}},
		{"built-in M jump", nil, []string{"M"}},
		{"built-in L jump", nil, []string{"L"}},
		{"built-in page up", nil, []string{"ctrl+u", "ctrl+b", "pageup"}},
		{"built-in page down", nil, []string{"ctrl+d", "ctrl+f", "pagedown"}},
		{"built-in visual mode", nil, []string{"v", "V"}},
		{"built-in rename", nil, []string{"r"}},
		{"built-in next search match", nil, []string{"n"}},
		{"built-in count prefix", nil, []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}},
	}
	newItemKeys := keymap.NewItem
	if newItemKeys == nil {
		newItemKeys = []string{"a", "N"}
	}
	newItemOwnsUpperN := false
	for _, key := range newItemKeys {
		if key == "N" {
			newItemOwnsUpperN = true
			break
		}
	}
	if !newItemOwnsUpperN {
		bindings = append(bindings, binding{"built-in previous search match", nil, []string{"N"}})
	}
	resetZoomKeys := keymap.ResetZoom
	if resetZoomKeys == nil {
		resetZoomKeys = []string{"ctrl+0", "0"}
	}
	resetZoomOwnsZero := false
	for _, key := range resetZoomKeys {
		if key == "0" {
			resetZoomOwnsZero = true
			break
		}
	}
	if !resetZoomOwnsZero {
		bindings = append(bindings, binding{"built-in count prefix", nil, []string{"0"}})
	}

	owners := make(map[string]string)
	for _, item := range bindings {
		keys := item.keys
		if keys == nil {
			keys = item.defaults
		}
		for _, key := range keys {
			if key == "" {
				return fmt.Errorf("keymap.%s contains an empty key; use an empty list to disable the action", item.name)
			}
			canonical := key
			if key == " " || strings.EqualFold(key, "space") {
				canonical = "space"
			}
			if owner, exists := owners[canonical]; exists && owner != item.name {
				if strings.HasPrefix(owner, "built-in ") || strings.HasPrefix(item.name, "built-in ") {
					return fmt.Errorf("keymap conflict: %q overlaps %s and %s in normal mode", key, owner, item.name)
				}
				return fmt.Errorf("keymap conflict: %q is assigned to both %s and %s in normal mode", key, owner, item.name)
			}
			owners[canonical] = item.name
		}
	}
	return nil
}

func Default() *Config {
	cfg := &Config{
		Version:         CurrentVersion,
		ShowPreviewText: true,
		GlobalMarks:     make(map[string]MarkConfig),
		Layout:          LayoutConfig{Parent: 2, Current: 5, Preview: 3},
	}
	cfg.normalize()
	return cfg
}

func LoadOrDefault(path string) (*Config, error) {
	cfg, err := LoadWithKeymap(path)
	if err != nil {
		return nil, err
	}
	return cfg, nil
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
	switch c.BorderStyle {
	case "", "rounded", "normal", "thick", "double", "ascii":
		if c.BorderStyle == "" {
			c.BorderStyle = "rounded"
		}
	default:
		c.BorderStyle = "rounded"
	}
	switch c.SortMode {
	case "", "name", "size", "time", "ext":
	default:
		c.SortMode = ""
		c.SortReverse = false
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
	if c.Openers == nil {
		c.Openers = []OpenerConfig{}
	}
	if c.IconPack.Names == nil {
		c.IconPack.Names = make(map[string]string)
	}
	if c.IconPack.Exts == nil {
		c.IconPack.Exts = make(map[string]string)
	}
	if c.Layout.Parent <= 0 || c.Layout.Current <= 0 || c.Layout.Preview <= 0 || c.Layout.Parent > 1000 || c.Layout.Current > 1000 || c.Layout.Preview > 1000 {
		c.Layout = LayoutConfig{Parent: 2, Current: 5, Preview: 3}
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
	if c.FileOps.RetryLimit < 0 || c.FileOps.RetryLimit == 0 && !c.FileOps.retryLimitSet {
		c.FileOps.RetryLimit = 2
	}
}

type extensionSection struct {
	Hooks            *[]HookConfig            `json:"hooks,omitempty"`
	PreviewProviders *[]PreviewProviderConfig `json:"preview_providers,omitempty"`
	Openers          *[]OpenerConfig          `json:"openers,omitempty"`
	HookTimeoutMS    *int                     `json:"hook_timeout_ms,omitempty"`
}

func loadOptionalJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return decodeStrictJSON(data, target)
}

func decodeStrictJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("unexpected trailing JSON data")
		}
		return err
	}
	return nil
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
	return mergeSettings(path, struct {
		Version         int                   `json:"version"`
		ShowPreviewText bool                  `json:"show_preview_text"`
		ShowPreview     bool                  `json:"show_preview,omitempty"`
		QuietMode       bool                  `json:"quiet_mode"`
		NoNoiseMode     bool                  `json:"no_noise_mode"`
		MinimalChrome   bool                  `json:"minimal_chrome"`
		Favourites      []string              `json:"favourites"`
		GlobalMarks     map[string]MarkConfig `json:"global_marks"`
		UIScale         int                   `json:"ui_scale"`
		SortMode        string                `json:"sort_mode,omitempty"`
		SortReverse     bool                  `json:"sort_reverse,omitempty"`
		ShowHidden      bool                  `json:"show_hidden,omitempty"`
		ShowSizes       bool                  `json:"show_sizes,omitempty"`
		NoIcons         bool                  `json:"no_icons,omitempty"`
		FirstRunDone    bool                  `json:"first_run_done"`
		Layout          LayoutConfig          `json:"layout,omitempty"`
		BorderStyle     string                `json:"border_style,omitempty"`
		CommandAliases  map[string]string     `json:"command_aliases,omitempty"`
	}{
		Version:         CurrentVersion,
		ShowPreviewText: c.ShowPreviewText,
		ShowPreview:     c.ShowPreview,
		QuietMode:       c.QuietMode,
		NoNoiseMode:     c.NoNoiseMode,
		MinimalChrome:   c.MinimalChrome,
		Favourites:      c.Favourites,
		GlobalMarks:     c.GlobalMarks,
		UIScale:         c.UIScale,
		SortMode:        c.SortMode,
		SortReverse:     c.SortReverse,
		ShowHidden:      c.ShowHidden,
		ShowSizes:       c.ShowSizes,
		NoIcons:         c.NoIcons,
		FirstRunDone:    c.FirstRunDone,
		Layout:          c.Layout,
		BorderStyle:     c.BorderStyle,
		CommandAliases:  c.CommandAliases,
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
		Openers:          &c.Openers,
		HookTimeoutMS:    &c.HookTimeoutMS,
	})
}

func saveJSON(path string, payload any) error {
	return saveJSONWithMode(path, payload, 0o644)
}

func saveJSONWithMode(path string, payload any, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".ofiles-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	defer temporary.Close()
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := temporary.Chmod(mode); err != nil {
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		return err
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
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

// Preserve custom and future configuration fields when saving runtime preferences.
func mergeSettings(path string, settings any) error {
	existing := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &existing); err != nil {
			return err
		}
		if existing == nil {
			existing = map[string]json.RawMessage{}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	updates := map[string]json.RawMessage{}
	if err := json.Unmarshal(encoded, &updates); err != nil {
		return err
	}
	for key, value := range updates {
		existing[key] = value
	}
	return saveJSON(path, existing)
}
