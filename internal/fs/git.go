package fs

import (
	"bytes"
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
	repoRoot, err := gitRepoRoot(dir)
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
			entry.refreshing = true
			gitStatusCache[repoRoot] = entry
			go refreshGitStatus(repoRoot)
		}
		gitStatusCacheMu.Unlock()
		return snapshot
	}
	gitStatusCacheMu.Unlock()

	snapshot := scanGitStatus(repoRoot, false)
	if snapshot.RepoRoot == "" {
		return snapshot
	}

	gitStatusCacheMu.Lock()
	gitStatusCache[repoRoot] = gitStatusCacheEntry{snapshot: snapshot}
	if !snapshot.Complete {
		entry := gitStatusCache[repoRoot]
		entry.refreshing = true
		gitStatusCache[repoRoot] = entry
		go refreshGitStatus(repoRoot)
	}
	gitStatusCacheMu.Unlock()
	return snapshot
}

func RefreshGitStatus(dir string) GitStatusSnapshot {
	repoRoot, err := gitRepoRoot(dir)
	if err != nil || repoRoot == "" {
		return GitStatusSnapshot{}
	}
	snapshot := scanGitStatus(repoRoot, true)
	if snapshot.RepoRoot == "" {
		return snapshot
	}
	gitStatusCacheMu.Lock()
	gitStatusCache[repoRoot] = gitStatusCacheEntry{snapshot: snapshot}
	gitStatusCacheMu.Unlock()
	return snapshot
}

func refreshGitStatus(repoRoot string) {
	snapshot := scanGitStatus(repoRoot, true)
	if snapshot.RepoRoot == "" {
		gitStatusCacheMu.Lock()
		entry := gitStatusCache[repoRoot]
		entry.refreshing = false
		gitStatusCache[repoRoot] = entry
		gitStatusCacheMu.Unlock()
		return
	}
	gitStatusCacheMu.Lock()
	gitStatusCache[repoRoot] = gitStatusCacheEntry{snapshot: snapshot}
	entry := gitStatusCache[repoRoot]
	entry.refreshing = false
	gitStatusCache[repoRoot] = entry
	gitStatusCacheMu.Unlock()
}

func scanGitStatus(repoRoot string, deep bool) GitStatusSnapshot {
	args := []string{"status", "--porcelain=v1", "--branch"}
	if deep {
		args = append(args, "-uall")
	} else {
		args = append(args, "-uno")
	}
	cmd := exec.Command("git", args...)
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

	lines := strings.Split(string(out), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			snapshot.Branch = parseBranchLine(line)
			continue
		}
		if len(line) <= 3 {
			continue
		}
		code := strings.TrimSpace(line[:2])
		file := strings.TrimSpace(line[3:])
		if file == "" {
			continue
		}
		if strings.Contains(file, " -> ") {
			parts := strings.Split(file, " -> ")
			file = parts[len(parts)-1]
		}
		absPath := filepath.Join(repoRoot, filepath.FromSlash(file))
		if relToRoot, err := filepath.Rel(repoRoot, absPath); err == nil && strings.HasPrefix(relToRoot, "../") {
			continue
		}
		snapshot.Status[filepath.Base(file)] = code
		if isConflictCode(code) {
			snapshot.Conflicts = append(snapshot.Conflicts, filepath.Base(file))
		}
		if code == "!!" {
			snapshot.Ignored = append(snapshot.Ignored, filepath.Base(file))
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
		return strings.ContainsRune(code, 'U') || strings.ContainsRune(code, 'D')
	}
}

func gitRepoRoot(dir string) (string, error) {
	rootCmd := exec.Command("git", "rev-parse", "--show-toplevel")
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

func GetGitBranch(dir string) string {
	snapshot := GetGitStatusSnapshot(dir)
	return snapshot.Branch
}

func ListGitBranches(dir string) ([]string, error) {
	repoRoot, err := gitRepoRoot(dir)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("git", "branch", "--format", "%(refname:short)")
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
	repoRoot, err := gitRepoRoot(dir)
	if err != nil {
		return err
	}
	cmd := exec.Command("git", "switch", branch)
	cmd.Dir = repoRoot
	return cmd.Run()
}

func CreateGitBranch(dir, branch, startPoint string) error {
	repoRoot, err := gitRepoRoot(dir)
	if err != nil {
		return err
	}
	args := []string{"switch", "-c", branch}
	if startPoint != "" {
		args = append(args, startPoint)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	return cmd.Run()
}

func StagePath(dir, path string) error {
	return runGitPathCommand(dir, "add", path)
}

func UnstagePath(dir, path string) error {
	return runGitPathCommand(dir, "restore", "--staged", path)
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
	repoRoot, err := gitRepoRoot(dir)
	if err != nil {
		return err
	}
	args := append([]string{action}, extra...)
	cmd := exec.Command("git", args...)
	cmd.Dir = repoRoot
	return cmd.Run()
}

func GetGitDiff(dir, file string) string {
	cmd := exec.Command("git", "diff", "--color=always", file)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return ""
	}
	return string(out)
}
