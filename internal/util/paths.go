package util

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
)

// ResolvePath resolves a path with support for ~ and relative paths
// If the path is relative, it's resolved relative to cwd
// ~ is expanded to the user's home directory
func ResolvePath(rawPath string, cwd string) (string, error) {
	resolved, err := ResolvePathLexical(rawPath, cwd)
	if err != nil {
		return "", err
	}
	if err := EnsureNoSymlinkLoop(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

// ResolvePathLexical expands ~ and joins relative paths without touching the
// filesystem. Use it when path validation will happen in a background task.
func ResolvePathLexical(rawPath string, cwd string) (string, error) {
	if strings.ContainsRune(rawPath, '\x00') || strings.ContainsRune(cwd, '\x00') {
		return "", fmt.Errorf("path contains a NUL byte")
	}
	if rawPath == "" {
		return cwd, nil
	}

	// Expand the current home or a named user's home. Unknown ~names stay
	// literal, matching shell path behavior instead of silently targeting the
	// current user's home.
	if rawPath == "~" || strings.HasPrefix(rawPath, "~"+string(filepath.Separator)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		rawPath = filepath.Join(home, strings.TrimLeft(rawPath[1:], string(filepath.Separator)))
	} else if strings.HasPrefix(rawPath, "~") {
		rest := rawPath[1:]
		username, suffix, _ := strings.Cut(rest, string(filepath.Separator))
		if account, err := user.Lookup(username); err == nil {
			rawPath = filepath.Join(account.HomeDir, suffix)
		}
	}

	// Resolve relative paths relative to cwd
	if !filepath.IsAbs(rawPath) {
		rawPath = filepath.Join(cwd, rawPath)
	}
	return filepath.Clean(rawPath), nil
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
