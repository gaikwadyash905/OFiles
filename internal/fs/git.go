package fs

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type GitStatusSnapshot struct {
	RepoRoot  string
	Branch    string
	Status    map[string]string
	Conflicts []string
	Ignored   []string
	Complete  bool
	FetchedAt time.Time
	FromCache bool
	NeedsDeep bool
}

type gitStatusCacheEntry struct {
	snapshot   GitStatusSnapshot
	refreshing bool
	generation uint64
}

var (
	gitStatusCacheMu sync.Mutex
	gitStatusCache   = make(map[string]gitStatusCacheEntry)
	gitStatusTTL     = 750 * time.Millisecond
)

func GetGitStatus(dir string) map[string]string {
	snapshot := GetGitStatusSnapshot(dir)
	return snapshot.Status
}

func GetGitStatusSnapshot(dir string) GitStatusSnapshot {
	return GetGitStatusSnapshotContext(context.Background(), dir)
}

func GetGitStatusSnapshotContext(ctx context.Context, dir string) GitStatusSnapshot {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil || repoRoot == "" {
		return GitStatusSnapshot{}
	}

	gitStatusCacheMu.Lock()
	entry, ok := gitStatusCache[repoRoot]
	if ok && !entry.refreshing && time.Since(entry.snapshot.FetchedAt) < gitStatusTTL {
		entry.snapshot.FromCache = true
		gitStatusCache[repoRoot] = entry
		snapshot := entry.snapshot
		gitStatusCacheMu.Unlock()
		return snapshot
	}
	if ok && entry.snapshot.Status != nil {
		snapshot := entry.snapshot
		if !entry.refreshing {
			entry.generation++
			entry.refreshing = true
			gitStatusCache[repoRoot] = entry
			go refreshGitStatus(repoRoot, entry.generation)
		}
		gitStatusCacheMu.Unlock()
		return snapshot
	}
	gitStatusCacheMu.Unlock()

	gitStatusCacheMu.Lock()
	entry = gitStatusCache[repoRoot]
	entry.generation++
	generation := entry.generation
	entry.refreshing = true
	gitStatusCache[repoRoot] = entry
	gitStatusCacheMu.Unlock()

	snapshot := scanGitStatusContext(ctx, repoRoot, false)
	if snapshot.RepoRoot == "" {
		finishGitStatusRefresh(repoRoot, generation)
		return snapshot
	}

	gitStatusCacheMu.Lock()
	entry = gitStatusCache[repoRoot]
	if entry.generation != generation {
		current := entry.snapshot
		gitStatusCacheMu.Unlock()
		if current.Status != nil {
			return current
		}
		return snapshot
	}
	entry.snapshot = snapshot
	entry.refreshing = false
	if !snapshot.Complete {
		entry.generation++
		entry.refreshing = true
	}
	refreshGeneration := entry.generation
	gitStatusCache[repoRoot] = entry
	gitStatusCacheMu.Unlock()
	if !snapshot.Complete {
		go refreshGitStatus(repoRoot, refreshGeneration)
	}
	return snapshot
}

func RefreshGitStatus(dir string) GitStatusSnapshot {
	return RefreshGitStatusContext(context.Background(), dir)
}

// RefreshGitStatusContext runs a complete status scan, including individual
// untracked paths, and replaces the cached snapshot for the worktree.
func RefreshGitStatusContext(ctx context.Context, dir string) GitStatusSnapshot {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil || repoRoot == "" {
		return GitStatusSnapshot{}
	}
	gitStatusCacheMu.Lock()
	entry := gitStatusCache[repoRoot]
	entry.generation++
	generation := entry.generation
	entry.refreshing = true
	gitStatusCache[repoRoot] = entry
	gitStatusCacheMu.Unlock()

	snapshot := scanGitStatusContext(ctx, repoRoot, true)
	if snapshot.RepoRoot == "" {
		finishGitStatusRefresh(repoRoot, generation)
		return snapshot
	}
	publishGitStatusSnapshot(repoRoot, generation, snapshot)
	return snapshot
}

func refreshGitStatus(repoRoot string, generation uint64) {
	snapshot := scanGitStatus(repoRoot, true)
	if snapshot.RepoRoot == "" {
		finishGitStatusRefresh(repoRoot, generation)
		return
	}
	publishGitStatusSnapshot(repoRoot, generation, snapshot)
}

func publishGitStatusSnapshot(repoRoot string, generation uint64, snapshot GitStatusSnapshot) bool {
	gitStatusCacheMu.Lock()
	entry := gitStatusCache[repoRoot]
	if entry.generation != generation {
		gitStatusCacheMu.Unlock()
		return false
	}
	entry.snapshot = snapshot
	entry.refreshing = false
	gitStatusCache[repoRoot] = entry
	gitStatusCacheMu.Unlock()
	return true
}

func finishGitStatusRefresh(repoRoot string, generation uint64) {
	gitStatusCacheMu.Lock()
	entry := gitStatusCache[repoRoot]
	if entry.generation == generation {
		entry.refreshing = false
		gitStatusCache[repoRoot] = entry
	}
	gitStatusCacheMu.Unlock()
}

func scanGitStatus(repoRoot string, deep bool) GitStatusSnapshot {
	return scanGitStatusContext(context.Background(), repoRoot, deep)
}

func scanGitStatusContext(ctx context.Context, repoRoot string, deep bool) GitStatusSnapshot {
	args := []string{"status", "--porcelain=v1", "--branch", "-z"}
	if deep {
		args = append(args, "-uall")
	} else {
		args = append(args, "-uno")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return GitStatusSnapshot{}
	}

	snapshot := GitStatusSnapshot{
		RepoRoot:  repoRoot,
		Status:    make(map[string]string),
		Complete:  deep,
		FetchedAt: time.Now(),
		NeedsDeep: !deep,
	}

	records := bytes.Split(out, []byte{0})
	for i := 0; i < len(records); i++ {
		record := string(records[i])
		if record == "" {
			continue
		}
		if strings.HasPrefix(record, "## ") {
			snapshot.Branch = parseBranchLine(record)
			continue
		}
		if len(record) < 4 || record[2] != ' ' {
			continue
		}
		code := record[:2]
		file := record[3:]
		if file == "" {
			continue
		}
		// In porcelain v1 -z, a rename record contains destination then source.
		if code[0] == 'R' || code[1] == 'R' || code[0] == 'C' || code[1] == 'C' {
			i++
		}
		absPath := filepath.Join(repoRoot, filepath.FromSlash(file))
		if relToRoot, err := filepath.Rel(repoRoot, absPath); err != nil || relToRoot == ".." || strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) {
			continue
		}
		snapshot.Status[file] = code
		if isConflictCode(code) {
			snapshot.Conflicts = append(snapshot.Conflicts, file)
		}
		if code == "!!" {
			snapshot.Ignored = append(snapshot.Ignored, file)
		}
	}
	return snapshot
}

func parseBranchLine(line string) string {
	line = strings.TrimPrefix(line, "## ")
	if line == "" {
		return ""
	}
	if idx := strings.Index(line, "..."); idx >= 0 {
		line = line[:idx]
	}
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "refs/heads/")
	return line
}

func isConflictCode(code string) bool {
	switch code {
	case "UU", "AA", "DD", "AU", "UA", "DU", "UD":
		return true
	default:
		return false
	}
}

func gitRepoRoot(dir string) (string, error) {
	return gitRepoRootContext(context.Background(), dir)
}

func gitRepoRootContext(ctx context.Context, dir string) (string, error) {
	rootCmd := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel")
	rootCmd.Dir = dir
	rootOut, err := rootCmd.Output()
	if err != nil {
		return "", err
	}
	repoRoot := strings.TrimSpace(string(rootOut))
	if repoRoot == "" {
		return "", nil
	}
	return repoRoot, nil
}

func GitRepoRoot(dir string) (string, error) {
	return gitRepoRoot(dir)
}

func GitRepoRootContext(ctx context.Context, dir string) (string, error) {
	return gitRepoRootContext(ctx, dir)
}

func GetGitBranch(dir string) string {
	snapshot := GetGitStatusSnapshot(dir)
	return snapshot.Branch
}

func ListGitBranches(dir string) ([]string, error) {
	return ListGitBranchesContext(context.Background(), dir)
}

func ListGitBranchesContext(ctx context.Context, dir string) ([]string, error) {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "git", "branch", "--format", "%(refname:short)")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	branches := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			branches = append(branches, line)
		}
	}
	return branches, nil
}

func SwitchGitBranch(dir, branch string) error {
	return SwitchGitBranchContext(context.Background(), dir, branch)
}

func SwitchGitBranchContext(ctx context.Context, dir, branch string) error {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "switch", branch)
	cmd.Dir = repoRoot
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git switch %q: %w: %s", branch, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func CreateGitBranch(dir, branch, startPoint string) error {
	return CreateGitBranchContext(context.Background(), dir, branch, startPoint)
}

func CreateGitBranchContext(ctx context.Context, dir, branch, startPoint string) error {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil {
		return err
	}
	args := []string{"switch", "-c", branch}
	if startPoint != "" {
		args = append(args, startPoint)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoRoot
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git switch -c %q: %w: %s", branch, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func StagePath(dir, path string) error {
	return StagePathContext(context.Background(), dir, path)
}

func StagePathContext(ctx context.Context, dir, path string) error {
	return runGitPathCommandContext(ctx, dir, "add", "--", path)
}

func UnstagePath(dir, path string) error {
	return UnstagePathContext(context.Background(), dir, path)
}

func UnstagePathContext(ctx context.Context, dir, path string) error {
	if err := runGitPathCommandContext(ctx, dir, "restore", "--staged", "--", path); err == nil {
		return nil
	} else {
		repoRoot, rootErr := gitRepoRootContext(ctx, dir)
		if rootErr != nil {
			return err
		}
		verifyHead := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "HEAD")
		verifyHead.Dir = repoRoot
		if headErr := verifyHead.Run(); headErr == nil {
			return err
		}
		// An unborn branch has no HEAD entry to restore from. Removing the
		// index entry preserves the working file and makes it untracked again.
		return runGitPathCommandContext(ctx, dir, "rm", "--cached", "--", path)
	}
}

func OpenGitDiffTool(dir, path string) error {
	repoRoot, err := gitRepoRoot(dir)
	if err != nil {
		return err
	}
	cmd := exec.Command("git", "difftool", "--no-prompt", "--", path)
	cmd.Dir = repoRoot
	return cmd.Run()
}

func runGitPathCommand(dir string, action string, extra ...string) error {
	return runGitPathCommandContext(context.Background(), dir, action, extra...)
}

func runGitPathCommandContext(ctx context.Context, dir string, action string, extra ...string) error {
	repoRoot, err := gitRepoRootContext(ctx, dir)
	if err != nil {
		return err
	}
	if len(extra) == 0 {
		return fmt.Errorf("git %s: missing path", action)
	}
	path := extra[len(extra)-1]
	absPath := path
	if !filepath.IsAbs(absPath) {
		absPath = filepath.Join(dir, absPath)
	}
	gitPath, err := filepath.Rel(repoRoot, filepath.Clean(absPath))
	if err != nil {
		return err
	}
	if gitPath == ".." || strings.HasPrefix(gitPath, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q is outside Git worktree", path)
	}
	extra[len(extra)-1] = gitPath
	args := append([]string{action}, extra...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoRoot
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w: %s", action, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func GetGitDiff(dir, file string) string {
	diff, _ := GetGitDiffContext(context.Background(), dir, file, false)
	return diff
}

// GetGitDiffContext returns the current worktree diff, or the cached diff when
// staged is true. The path is interpreted relative to dir by Git.
func GetGitDiffContext(ctx context.Context, dir, file string, staged bool) (string, error) {
	args := []string{"diff", "--color=always"}
	if staged {
		args = append(args, "--cached")
	}
	args = append(args, "--", file)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("git diff: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
