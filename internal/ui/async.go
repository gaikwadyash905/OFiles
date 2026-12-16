package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

// --- Carousel (parent/child pane) async updates ---

type CarouselUpdateMsg struct {
	Token       int64
	ParentFiles []models.FileInfo
	ChildFiles  []models.FileInfo
}

func (a *App) updateCarouselCmd(token int64) tea.Cmd {
	cwd := a.state.Cwd
	var targetChildDir string
	if len(a.state.Files) > 0 && a.state.Cursor < len(a.state.Files) {
		f := a.state.Files[a.state.Cursor]
		if f.IsDir {
			targetChildDir = filepath.Join(cwd, f.Name)
		}
	}

	return func() tea.Msg {
		var parentFiles []models.FileInfo
		var childFiles []models.FileInfo

		parentDir := filepath.Dir(cwd)
		if parentDir != cwd {
			parentFiles, _ = fs.ListDir(parentDir)
		}

		if targetChildDir != "" {
			childFiles, _ = fs.ListDir(targetChildDir)
		}

		return CarouselUpdateMsg{
			Token:       token,
			ParentFiles: parentFiles,
			ChildFiles:  childFiles,
		}
	}
}

// --- Git status async fetch ---

type GitStatusMsg struct {
	Token     int64
	RepoRoot  string
	Status    map[string]string
	Branch    string
	Conflicts []string
	Ignored   []string
	Complete  bool
	Diff      string // diff for the currently selected file if applicable
}

type GitStatusRefreshMsg struct {
	Token int64
}

type GitChangesMsg struct {
	Cwd      string
	RepoRoot string
	Changes  []models.GitChange
	Err      error
}

type GitRootLookupMsg struct {
	Cwd  string
	Root string
	Err  error
}

type GitBranchesMsg struct {
	Cwd      string
	Branches []string
	Err      error
}

type GitBranchChangedMsg struct {
	Cwd    string
	Action string
	Err    error
}

func findGitRootCmd(cwd string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		root, err := fs.GitRepoRootContext(ctx, cwd)
		return GitRootLookupMsg{Cwd: cwd, Root: root, Err: err}
	}
}

func listGitBranchesCmd(cwd string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		branches, err := fs.ListGitBranchesContext(ctx, cwd)
		return GitBranchesMsg{Cwd: cwd, Branches: branches, Err: err}
	}
}

func changeGitBranchCmd(cwd, branch, startPoint string, create bool, action string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		if create {
			err = fs.CreateGitBranchContext(ctx, cwd, branch, startPoint)
		} else {
			err = fs.SwitchGitBranchContext(ctx, cwd, branch)
		}
		return GitBranchChangedMsg{Cwd: cwd, Action: action, Err: err}
	}
}

func listGitChangesCmd(cwd string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		snapshot := fs.RefreshGitStatusContext(ctx, cwd)
		if err := ctx.Err(); err != nil {
			return GitChangesMsg{Cwd: cwd, Err: err}
		}
		changes := make([]models.GitChange, 0, len(snapshot.Status))
		for path, status := range snapshot.Status {
			changes = append(changes, models.GitChange{Path: path, Status: status})
		}
		sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
		return GitChangesMsg{Cwd: cwd, RepoRoot: snapshot.RepoRoot, Changes: changes}
	}
}

func fetchGitStatusCmd(ctx context.Context, cwd string, selectedFile string, currentStatus map[string]string, token int64) tea.Cmd {
	return func() tea.Msg {
		snapshot := fs.GetGitStatusSnapshotContext(ctx, cwd)
		if ctx.Err() != nil {
			return nil
		}
		status := currentStatus
		conflicts := []string(nil)
		ignored := []string(nil)
		if snapshot.RepoRoot != "" {
			status, conflicts, ignored = projectGitSnapshot(snapshot, cwd)
		}
		diff := ""
		if selectedFile != "" {
			fileStatus := status[selectedFile]
			diff = gitDiffPreview(ctx, cwd, selectedFile, fileStatus)
		}
		return GitStatusMsg{
			Token:     token,
			RepoRoot:  snapshot.RepoRoot,
			Status:    status,
			Branch:    snapshot.Branch,
			Conflicts: conflicts,
			Ignored:   ignored,
			Complete:  snapshot.Complete,
			Diff:      diff,
		}
	}
}

func gitDiffPreview(ctx context.Context, cwd, path, status string) string {
	if len(status) != 2 || strings.ContainsRune(status, 'U') || status == "??" {
		return ""
	}
	var sections []string
	if status[0] != ' ' {
		if diff, err := fs.GetGitDiffContext(ctx, cwd, path, true); err == nil && strings.TrimSpace(diff) != "" {
			sections = append(sections, "STAGED CHANGES\n"+diff)
		}
	}
	if status[1] != ' ' {
		if diff, err := fs.GetGitDiffContext(ctx, cwd, path, false); err == nil && strings.TrimSpace(diff) != "" {
			sections = append(sections, "WORKTREE CHANGES\n"+diff)
		}
	}
	return strings.Join(sections, "\n")
}

// Map repo-relative paths onto the current Miller column. Nested changes mark
// their immediate parent directory without leaking into unrelated siblings.
func projectGitSnapshot(snapshot fs.GitStatusSnapshot, cwd string) (map[string]string, []string, []string) {
	status := make(map[string]string)
	relDir, err := filepath.Rel(snapshot.RepoRoot, cwd)
	if err != nil || relDir == ".." || strings.HasPrefix(relDir, ".."+string(filepath.Separator)) {
		return status, nil, nil
	}
	prefix := ""
	if relDir != "." {
		prefix = filepath.ToSlash(relDir) + "/"
	}
	for path, code := range snapshot.Status {
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		visible := strings.SplitN(strings.TrimPrefix(path, prefix), "/", 2)[0]
		if visible == "" {
			continue
		}
		if old, ok := status[visible]; !ok || gitStatusPriority(code) > gitStatusPriority(old) {
			status[visible] = code
		}
	}
	var conflicts, ignored []string
	for _, path := range snapshot.Conflicts {
		if strings.HasPrefix(path, prefix) {
			conflicts = append(conflicts, strings.TrimPrefix(path, prefix))
		}
	}
	for _, path := range snapshot.Ignored {
		if strings.HasPrefix(path, prefix) {
			ignored = append(ignored, strings.SplitN(strings.TrimPrefix(path, prefix), "/", 2)[0])
		}
	}
	return status, conflicts, ignored
}

func gitStatusPriority(code string) int {
	if strings.ContainsRune(code, 'U') {
		return 5
	}
	if strings.ContainsRune(code, 'D') {
		return 4
	}
	if strings.ContainsRune(code, 'M') {
		return 3
	}
	if strings.ContainsRune(code, 'A') {
		return 2
	}
	if code == "??" {
		return 1
	}
	return 0
}

// --- Image preview clear ---

type ClearPreviewMsg struct{}

func clearPreviewCmd(ctx context.Context, kittenPath string, token int64) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return ClearPreviewMsg{}
		}
		if kittenPath != "" {
			clearCmd := exec.CommandContext(ctx, kittenPath, "icat", "--clear")
			clearCmd.Stdout = os.Stdout
			_ = clearCmd.Run()
		}
		return ClearPreviewMsg{}
	}
}
