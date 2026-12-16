package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// planPasteItems gives every source a distinct target before workers start.
// Staged sources are protected from being overwritten by another item in the
// same batch, even when their basenames collide in the destination folder.
func planPasteItems(action, cwd string, staged map[string]bool) ([]jobItem, int, error) {
	return planPasteItemsContext(context.Background(), action, cwd, staged)
}

func planPasteItemsContext(ctx context.Context, action, cwd string, staged map[string]bool) ([]jobItem, int, error) {
	return planPasteItemsContextWithCaseMode(ctx, action, cwd, staged, runtime.GOOS == "windows" || runtime.GOOS == "darwin")
}

func planPasteItemsContextWithCaseMode(ctx context.Context, action, cwd string, staged map[string]bool, caseInsensitive bool) ([]jobItem, int, error) {
	if action != "copy" && action != "move" {
		return nil, 0, fmt.Errorf("unsupported paste action %q", action)
	}
	sources := make([]string, 0, len(staged))
	protected := make(map[string]bool, len(staged))
	for source, selected := range staged {
		if !selected || source == "" {
			continue
		}
		source = filepath.Clean(source)
		sourceKey := pastePathKey(source, caseInsensitive)
		if protected[sourceKey] {
			continue
		}
		protected[sourceKey] = true
		sources = append(sources, source)
	}
	sort.Strings(sources)
	items := make([]jobItem, 0, len(sources))
	reserved := make(map[string]bool, len(sources))
	renamed := 0
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return nil, renamed, err
		}
		destination := filepath.Join(cwd, filepath.Base(source))
		if action == "move" && source == destination {
			continue
		}
		destinationKey := pastePathKey(destination, caseInsensitive)
		if protected[destinationKey] || reserved[destinationKey] {
			var err error
			destination, err = uniquePasteTargetContextWithCaseMode(ctx, destination, protected, reserved, caseInsensitive)
			if err != nil {
				return nil, 0, err
			}
			renamed++
		}
		reserved[pastePathKey(destination, caseInsensitive)] = true
		items = append(items, jobItem{src: source, dst: destination})
	}
	return items, renamed, nil
}

func uniquePasteTarget(path string, protected, reserved map[string]bool) (string, error) {
	return uniquePasteTargetContext(context.Background(), path, protected, reserved)
}

func uniquePasteTargetContext(ctx context.Context, path string, protected, reserved map[string]bool) (string, error) {
	return uniquePasteTargetContextWithCaseMode(ctx, path, protected, reserved, runtime.GOOS == "windows" || runtime.GOOS == "darwin")
}

func uniquePasteTargetContextWithCaseMode(ctx context.Context, path string, protected, reserved map[string]bool, caseInsensitive bool) (string, error) {
	dir, name := filepath.Dir(path), filepath.Base(path)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" { // Dotfiles such as .env have no extension.
		base, ext = name, ""
	}
	for index := 1; index <= 10_000; index++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		candidate := filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", base, index, ext))
		candidateKey := pastePathKey(candidate, caseInsensitive)
		if protected[candidateKey] || reserved[candidateKey] {
			continue
		}
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		} else if err != nil {
			return "", err
		}
	}
	return "", fmt.Errorf("cannot find a free paste name for %q", path)
}

func pastePathKey(path string, caseInsensitive bool) string {
	path = filepath.Clean(path)
	if caseInsensitive {
		return strings.ToLower(path)
	}
	return path
}
