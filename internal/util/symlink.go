package util

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var ErrSymlinkLoop = errors.New("symlink loop detected")

func EnsureNoSymlinkLoop(path string) error {
	if path == "" {
		return nil
	}
	checkPath := filepath.Clean(path)
	if !filepath.IsAbs(checkPath) {
		absPath, err := filepath.Abs(checkPath)
		if err == nil {
			checkPath = absPath
		}
	}
	for {
		info, err := os.Lstat(checkPath)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				if err := ensureSymlinkChainNoLoop(checkPath); err != nil {
					return err
				}
			}
			return nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			if isSymlinkLoopErr(err) {
				return fmt.Errorf("%w: %s", ErrSymlinkLoop, checkPath)
			}
			return nil
		}
		parent := filepath.Dir(checkPath)
		if parent == checkPath {
			return nil
		}
		checkPath = parent
	}
}

func ensureSymlinkChainNoLoop(path string) error {
	seen := make(map[string]struct{})
	current := filepath.Clean(path)
	for depth := 0; depth < 256; depth++ {
		if _, ok := seen[current]; ok {
			return fmt.Errorf("%w: %s", ErrSymlinkLoop, current)
		}
		seen[current] = struct{}{}

		info, err := os.Lstat(current)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if isSymlinkLoopErr(err) {
				return fmt.Errorf("%w: %s", ErrSymlinkLoop, current)
			}
			return nil
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return nil
		}
		target, err := os.Readlink(current)
		if err != nil {
			if isSymlinkLoopErr(err) {
				return fmt.Errorf("%w: %s", ErrSymlinkLoop, current)
			}
			return nil
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(current), target)
		}
		current = filepath.Clean(target)
	}
	return fmt.Errorf("%w: %s", ErrSymlinkLoop, path)
}

func isSymlinkLoopErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.ELOOP) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "too many") && strings.Contains(msg, "symbolic")
}
