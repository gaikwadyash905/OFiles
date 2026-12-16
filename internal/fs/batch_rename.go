package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// RenamePlan describes one source and its destination in a batch rename.
type RenamePlan struct {
	Source      string
	Destination string
}

// PlanBatchRename applies a regular-expression replacement to each selected
// basename and rejects invalid names and destination collisions before edits.
func PlanBatchRename(paths []string, expression, replacement string) ([]RenamePlan, error) {
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return nil, fmt.Errorf("invalid rename pattern: %w", err)
	}
	key := batchRenamePathKey
	unique := make(map[string]bool, len(paths))
	cleanPaths := make([]string, 0, len(paths))
	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve rename source %q: %w", path, err)
		}
		clean := filepath.Clean(abs)
		if unique[key(clean)] {
			continue
		}
		unique[key(clean)] = true
		if filepath.Base(clean) == string(filepath.Separator) || filepath.Base(clean) == "." {
			return nil, fmt.Errorf("refusing to rename filesystem root %q", clean)
		}
		cleanPaths = append(cleanPaths, clean)
	}

	plan := make([]RenamePlan, 0, len(cleanPaths))
	targets := make(map[string]string, len(cleanPaths))
	for _, source := range cleanPaths {
		if _, err := os.Lstat(source); err != nil {
			return nil, fmt.Errorf("inspect rename source %q: %w", source, err)
		}
		oldName := filepath.Base(source)
		newName := pattern.ReplaceAllString(oldName, replacement)
		if newName == oldName {
			continue
		}
		if newName == "" || newName == "." || newName == ".." || filepath.Base(newName) != newName || strings.ContainsRune(newName, 0) {
			return nil, fmt.Errorf("pattern produces invalid filename %q from %q", newName, oldName)
		}
		destination := filepath.Join(filepath.Dir(source), newName)
		targetKey := key(destination)
		if previous, exists := targets[targetKey]; exists {
			return nil, fmt.Errorf("multiple items would be renamed to %q (including %q)", destination, previous)
		}
		targets[targetKey] = source
		plan = append(plan, RenamePlan{Source: source, Destination: destination})
	}
	plannedSources := make(map[string]bool, len(plan))
	for _, item := range plan {
		plannedSources[key(item.Source)] = true
	}
	for _, item := range plan {
		if _, err := os.Lstat(item.Destination); err == nil {
			if !plannedSources[key(item.Destination)] {
				return nil, fmt.Errorf("rename destination already exists: %q", item.Destination)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("inspect rename destination %q: %w", item.Destination, err)
		}
	}
	return plan, nil
}

func batchRenamePathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// ApplyBatchRename moves all sources aside before installing final names. This
// supports rename cycles and rolls the batch back if a later move fails.
func ApplyBatchRename(plan []RenamePlan) error {
	if len(plan) == 0 {
		return nil
	}
	items := make([]batchRenameItem, len(plan))
	for i, item := range plan {
		source, err := filepath.Abs(item.Source)
		if err != nil {
			return fmt.Errorf("resolve rename source: %w", err)
		}
		destination, err := filepath.Abs(item.Destination)
		if err != nil {
			return fmt.Errorf("resolve rename destination: %w", err)
		}
		source, destination = filepath.Clean(source), filepath.Clean(destination)
		if filepath.Dir(source) != filepath.Dir(destination) || filepath.Base(source) == string(filepath.Separator) || filepath.Base(destination) == string(filepath.Separator) {
			return fmt.Errorf("batch rename must keep each item in its original directory")
		}
		items[i] = batchRenameItem{plan: RenamePlan{Source: source, Destination: destination}}
	}
	if err := validateBatchRenamePlan(items); err != nil {
		return err
	}

	for i := range items {
		tempDir, err := os.MkdirTemp(filepath.Dir(items[i].plan.Source), ".ofiles-rename-")
		if err != nil {
			return rollbackBatchRename(items, fmt.Errorf("prepare rename batch: %w", err))
		}
		items[i].tempDir = tempDir
		items[i].tempPath = filepath.Join(tempDir, "item")
		if err := renameFileNoReplace(items[i].plan.Source, items[i].tempPath); err != nil {
			return rollbackBatchRename(items, fmt.Errorf("stage %q for batch rename: %w", items[i].plan.Source, err))
		}
		items[i].staged = true
	}

	for i := range items {
		if err := renameFileNoReplace(items[i].tempPath, items[i].plan.Destination); err != nil {
			return rollbackBatchRename(items, fmt.Errorf("rename %q to %q: %w", items[i].plan.Source, items[i].plan.Destination, err))
		}
		items[i].staged = false
		items[i].committed = true
	}
	var cleanupErr error
	for _, item := range items {
		if err := os.Remove(item.tempDir); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("remove temporary rename directory %q: %w", item.tempDir, err))
		}
		InvalidateDirCache(filepath.Dir(item.plan.Source))
	}
	if cleanupErr != nil {
		return fmt.Errorf("batch rename completed but cleanup failed: %w", cleanupErr)
	}
	return nil
}

type batchRenameItem struct {
	plan      RenamePlan
	tempDir   string
	tempPath  string
	staged    bool
	committed bool
}

func validateBatchRenamePlan(items []batchRenameItem) error {
	sources, targets := make(map[string]bool, len(items)), make(map[string]bool, len(items))
	for _, item := range items {
		source, target := batchRenamePathKey(item.plan.Source), batchRenamePathKey(item.plan.Destination)
		if sources[source] || targets[target] {
			return fmt.Errorf("batch rename contains duplicate paths")
		}
		sources[source], targets[target] = true, true
		if _, err := os.Lstat(source); err != nil {
			return fmt.Errorf("inspect rename source %q: %w", source, err)
		}
	}
	for _, item := range items {
		if _, err := os.Lstat(item.plan.Destination); err == nil {
			if !sources[batchRenamePathKey(item.plan.Destination)] {
				return fmt.Errorf("rename destination already exists: %q", item.plan.Destination)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect rename destination %q: %w", item.plan.Destination, err)
		}
	}
	return nil
}

func rollbackBatchRename(items []batchRenameItem, cause error) error {
	var rollbackErr error
	for i := len(items) - 1; i >= 0; i-- {
		item := &items[i]
		if item.committed {
			if err := renameFileNoReplace(item.plan.Destination, item.tempPath); err != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("move %q back into rollback staging: %w", item.plan.Destination, err))
			} else {
				item.committed = false
				item.staged = true
			}
		}
	}
	for i := len(items) - 1; i >= 0; i-- {
		item := &items[i]
		if item.staged {
			if err := renameFileNoReplace(item.tempPath, item.plan.Source); err != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("restore original name %q: %w", item.plan.Source, err))
			} else {
				item.staged = false
			}
		}
	}
	for _, item := range items {
		if item.tempDir != "" {
			if err := os.Remove(item.tempDir); err != nil && !errors.Is(err, os.ErrNotExist) {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("remove rollback directory %q: %w", item.tempDir, err))
			}
		}
	}
	return errors.Join(cause, rollbackErr)
}
