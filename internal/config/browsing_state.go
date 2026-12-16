package config

import (
	"fmt"
	"os"
)

// Browsing state never rewrites init.lua or legacy JSON configuration. Explicit
// Lua settings override saved view preferences; user pins and marks survive reload.
type browsingState struct {
	Version      int                    `json:"version"`
	View         *viewPreferences       `json:"view,omitempty"`
	Favourites   *[]string              `json:"favourites,omitempty"`
	GlobalMarks  *map[string]MarkConfig `json:"global_marks,omitempty"`
	FirstRunDone bool                   `json:"first_run_done"`
}

type viewPreferences struct {
	ShowPreviewText bool   `json:"show_preview_text"`
	ShowPreview     bool   `json:"show_preview"`
	ShowHidden      bool   `json:"show_hidden"`
	ShowSizes       bool   `json:"show_sizes"`
	NoIcons         bool   `json:"no_icons"`
	SortMode        string `json:"sort_mode"`
	SortReverse     bool   `json:"sort_reverse"`
	QuietMode       bool   `json:"quiet_mode"`
	NoNoiseMode     bool   `json:"no_noise_mode"`
	MinimalChrome   bool   `json:"minimal_chrome"`
	UIScale         int    `json:"ui_scale"`
}

func loadBrowsingState(path string) (browsingState, error) {
	state := browsingState{Version: 1}
	statePath := siblingPath(path, "state.json")
	data, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		return state, nil
	}
	if err == nil {
		err = decodeStrictJSON(data, &state)
	}
	if err != nil {
		return state, fmt.Errorf("load browsing state %q: %w", statePath, err)
	}
	if state.Version != 1 {
		return state, fmt.Errorf("unsupported browsing state version %d in %q", state.Version, statePath)
	}
	return state, nil
}

func (s browsingState) applyView(cfg *Config) {
	if v := s.View; v != nil {
		cfg.ShowPreviewText, cfg.ShowPreview = v.ShowPreviewText, v.ShowPreview
		cfg.ShowHidden, cfg.ShowSizes, cfg.NoIcons = v.ShowHidden, v.ShowSizes, v.NoIcons
		cfg.SortMode, cfg.SortReverse = v.SortMode, v.SortReverse
		cfg.QuietMode, cfg.NoNoiseMode, cfg.MinimalChrome = v.QuietMode, v.NoNoiseMode, v.MinimalChrome
		cfg.UIScale = v.UIScale
	}
}

func (s browsingState) applyNavigation(cfg *Config) {
	if s.Favourites != nil {
		cfg.Favourites = *s.Favourites
	}
	if s.GlobalMarks != nil {
		cfg.GlobalMarks = *s.GlobalMarks
	}
	cfg.FirstRunDone = cfg.FirstRunDone || s.FirstRunDone
}

func (s browsingState) save(path string) error {
	// saveJSON uses an atomic replacement and preserves an existing file's mode.
	// No executable configuration or credentials are stored here.
	return saveJSONWithMode(siblingPath(path, "state.json"), s, 0o600)
}

func (c *Config) SaveBrowsingState(path string) error {
	s, err := loadBrowsingState(path)
	if err != nil {
		return err
	}
	s.View = &viewPreferences{
		ShowPreviewText: c.ShowPreviewText, ShowPreview: c.ShowPreview,
		ShowHidden: c.ShowHidden, ShowSizes: c.ShowSizes, NoIcons: c.NoIcons,
		SortMode: c.SortMode, SortReverse: c.SortReverse,
		QuietMode: c.QuietMode, NoNoiseMode: c.NoNoiseMode, MinimalChrome: c.MinimalChrome,
		UIScale: c.UIScale,
	}
	favourites := append([]string{}, c.Favourites...)
	marks := c.GlobalMarks
	s.Favourites, s.GlobalMarks = &favourites, &marks
	return s.save(path)
}

func SaveFavourites(path string, favourites []string) error {
	s, err := loadBrowsingState(path)
	if err != nil {
		return err
	}
	if favourites == nil {
		favourites = []string{}
	}
	s.Favourites = &favourites
	return s.save(path)
}

func SaveFirstRunDone(path string) error {
	s, err := loadBrowsingState(path)
	if err != nil {
		return err
	}
	s.FirstRunDone = true
	return s.save(path)
}
