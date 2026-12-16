package ui

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/search"
)

const finderPathLimit = 100_000
const fzfResultPageSize = 200

var errFinderLimit = errors.New("finder path limit reached")

type finderScanMsg struct {
	sequence  uint64
	root      string
	project   bool
	paths     []string
	index     *search.FuzzyIndex
	truncated bool
	err       error
}

type folderFzfIndexMsg struct {
	sequence uint64
	cwd      string
	index    *search.FuzzyIndex
}

func scanFinderPaths(ctx context.Context, root string) ([]string, bool, error) {
	paths, truncated, usedGit, err := scanGitFinderPaths(ctx, root)
	if usedGit || err != nil {
		return paths, truncated, err
	}
	return scanFilesystemFinderPaths(ctx, root)
}

// scanGitFinderPaths uses Git's ignore rules when the root is in a worktree.
// The boolean is false when Git cannot index this directory, so callers can
// fall back to walking the filesystem.
func scanGitFinderPaths(ctx context.Context, root string) ([]string, bool, bool, error) {
	cmd := exec.CommandContext(ctx, "git", "ls-files", "--cached", "--others", "--exclude-standard", "-z", "--", ".")
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, false, err
	}
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return nil, false, false, ctx.Err()
		}
		return nil, false, false, nil
	}
	paths := make([]string, 0, 1024)
	seen := make(map[string]bool)
	reader := bufio.NewReader(stdout)
	truncated := false
	for {
		record, readErr := reader.ReadString(0)
		if readErr != nil && readErr != io.EOF {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if ctx.Err() != nil {
				return nil, false, false, ctx.Err()
			}
			return nil, false, false, readErr
		}
		relative := strings.TrimSuffix(record, "\x00")
		if relative != "" && !filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			// The index may contain a path that has since been deleted.
			if _, statErr := os.Lstat(filepath.Join(root, relative)); statErr == nil {
				for path := relative; path != "."; path = filepath.Dir(path) {
					if !seen[path] {
						if len(paths) == finderPathLimit {
							truncated = true
							break
						}
						seen[path] = true
						paths = append(paths, path)
					}
				}
			}
		}
		if truncated || readErr == io.EOF {
			break
		}
	}
	if truncated {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	} else if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return nil, false, false, ctx.Err()
		}
		return nil, false, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, false, err
	}
	sort.Strings(paths)
	return paths, truncated, true, nil
}

func scanFilesystemFinderPaths(ctx context.Context, root string) ([]string, bool, error) {
	paths := make([]string, 0, 1024)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			// An unreadable child must not hide the rest of the tree.
			return nil
		}
		if path == root {
			return nil
		}
		if entry.Name() == ".git" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if len(paths) == finderPathLimit {
			return errFinderLimit
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		paths = append(paths, relative)
		return nil
	})
	if errors.Is(err, errFinderLimit) {
		return paths, true, nil
	}
	return paths, false, err
}

func (a *App) closeFzf() {
	if a.fzfScanCancel != nil {
		a.fzfScanCancel()
		a.fzfScanCancel = nil
	}
	a.state.Mode = models.ModeNormal
	a.state.FzfQuery = ""
	a.state.FzfCursor = 0
	a.state.FzfResults = nil
	a.state.FzfMatchCount = 0
	a.state.FzfRecursive = false
	a.state.FzfLoading = false
	a.state.FzfTruncated = false
	a.state.FzfIncludeIgnored = false
	a.state.FzfProject = false
	a.fzfPaths = nil
	a.fzfIndex = nil
	a.fzfRoot = ""
}

func (a *App) openFolderFzf() tea.Cmd {
	a.closeFzf()
	a.state.PendingKey = ""
	a.state.Message = ""
	a.clearCount()
	a.fzfScanSequence++
	sequence := a.fzfScanSequence
	cwd := filepath.Clean(a.state.Cwd)
	names := make([]string, 0, len(a.state.AllFiles))
	for _, file := range a.state.AllFiles {
		names = append(names, file.Name)
	}
	a.state.Mode = models.ModeFZF
	a.state.FzfLoading = true
	return func() tea.Msg {
		return folderFzfIndexMsg{sequence: sequence, cwd: cwd, index: search.NewFuzzyIndex(names)}
	}
}

func (a *App) moveFzfCursorDown(steps int) {
	for step := 0; step < steps; step++ {
		if a.state.FzfCursor < len(a.state.FzfResults)-1 {
			a.state.FzfCursor++
			continue
		}
		if a.fzfIndex == nil || len(a.state.FzfResults) >= a.state.FzfMatchCount {
			return
		}
		limit := min(len(a.state.FzfResults)+fzfResultPageSize, a.state.FzfMatchCount)
		a.state.FzfResults, _ = a.fzfIndex.FindTop(a.state.FzfQuery, limit)
		if a.state.FzfCursor < len(a.state.FzfResults)-1 {
			a.state.FzfCursor++
		}
	}
}

func (a *App) openRecursiveFinder(includeIgnored, project bool) tea.Cmd {
	a.closeFzf()
	a.state.PendingKey = ""
	a.state.Message = ""
	a.clearCount()
	a.fzfScanSequence++
	sequence := a.fzfScanSequence
	root := filepath.Clean(a.state.Cwd)
	ctx, cancel := context.WithCancel(context.Background())
	a.fzfScanCancel = cancel
	a.fzfRoot = root
	a.state.Mode = models.ModeFZF
	a.state.FzfRecursive = true
	a.state.FzfLoading = true
	a.state.FzfIncludeIgnored = includeIgnored
	a.state.FzfProject = project
	return func() tea.Msg {
		if project {
			if repoRoot, err := finderGitRoot(ctx, root); err == nil && repoRoot != "" {
				root = repoRoot
			} else if ctx.Err() != nil {
				return finderScanMsg{sequence: sequence, err: ctx.Err()}
			} else {
				project = false
			}
		}
		var paths []string
		var truncated bool
		var err error
		if includeIgnored {
			paths, truncated, err = scanFilesystemFinderPaths(ctx, root)
		} else {
			paths, truncated, err = scanFinderPaths(ctx, root)
		}
		var index *search.FuzzyIndex
		if err == nil {
			index = search.NewFuzzyIndex(paths)
		}
		return finderScanMsg{sequence: sequence, root: root, project: project, paths: paths, index: index, truncated: truncated, err: err}
	}
}

func finderGitRoot(ctx context.Context, cwd string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel")
	cmd.Dir = cwd
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	root := strings.TrimSuffix(string(output), "\n")
	if root == "" {
		return "", errors.New("empty Git root")
	}
	return filepath.Clean(root), nil
}

func (a *App) jumpToFoundPath(relative string) (tea.Model, tea.Cmd) {
	root := a.fzfRoot
	target := filepath.Join(root, relative)
	parent := filepath.Dir(target)
	name := filepath.Base(target)
	a.closeFzf()
	return a, a.loadDirectory(parent, &directoryNavigation{Target: parent, Source: a.captureHistory(), Select: name, ShowHidden: strings.HasPrefix(name, "."), ErrorPrefix: "Find: "})
}
