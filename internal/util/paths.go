package util

import (
	"os"
	"path/filepath"
	"strings"
)

// ResolvePath resolves a path with support for ~ and relative paths
// If the path is relative, it's resolved relative to cwd
// ~ is expanded to the user's home directory
func ResolvePath(rawPath string, cwd string) (string, error) {
	if rawPath == "" {
		return cwd, nil
	}

	// Handle ~ expansion
	if strings.HasPrefix(rawPath, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		rawPath = filepath.Join(home, rawPath[1:])
	}

	// Resolve relative paths relative to cwd
	if !filepath.IsAbs(rawPath) {
		rawPath = filepath.Join(cwd, rawPath)
	}
	resolved := filepath.Clean(rawPath)
	if err := EnsureNoSymlinkLoop(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// ResolveMultiplePaths resolves multiple paths with the same logic
func ResolveMultiplePaths(paths []string, cwd string) ([]string, error) {
	resolved := make([]string, 0, len(paths))
	for _, p := range paths {
		r, err := ResolvePath(p, cwd)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, r)
	}
	return resolved, nil
}

// IsDirectory checks if a path is a directory
func IsDirectory(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// PathExists checks if a path exists
func PathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IfDirAppendBase appends the basename of src to dst if dst is a directory
func IfDirAppendBase(src, dst string) (string, error) {
	isDir, err := IsDirectory(dst)
	if err != nil {
		// If dst doesn't exist, it's not a directory
		return dst, nil
	}
	if isDir {
		return filepath.Join(dst, filepath.Base(src)), nil
	}
	return dst, nil
}
