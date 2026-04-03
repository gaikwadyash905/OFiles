package ui

import (
	"os"
	"path/filepath"
	"strings"
)

var (
	iconCache = make(map[string]string)
	assetsDir string
)

func InitIcons(path string) {
	assetsDir = path
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".svg") {
			name := strings.TrimSuffix(e.Name(), ".svg")
			iconCache[name] = filepath.Join(path, e.Name())
		}
	}
}

func IconFor(name string, isDir bool) string {
	nameLower := strings.ToLower(name)
	if isDir {
		// Check for specific folder icon
		// e.g. "src" -> "folder-src"
		specific := "folder-" + nameLower
		if p, ok := iconCache[specific]; ok {
			return p
		}
		// Check for "folder-<name>-open" if we wanted open state, but for now just base

		if p, ok := iconCache["folder"]; ok {
			return p
		}
		return ""
	}

	// Check exact filename first (e.g. Dockerfile)
	if p, ok := iconCache[nameLower]; ok {
		return p
	}

	// Check extension
	ext := strings.TrimPrefix(filepath.Ext(name), ".")
	if p, ok := iconCache[strings.ToLower(ext)]; ok {
		return p
	}

	// Fallback
	if p, ok := iconCache["file"]; ok {
		return p
	}
	return ""
}
