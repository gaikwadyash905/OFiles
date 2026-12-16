package ui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

func isConflictCode(code string) bool {
	switch code {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	default:
		return strings.Contains(code, "U") || strings.Contains(code, "D")
	}
}

func (a *App) selectedFilePath() (string, string, bool) {
	if len(a.state.Files) == 0 || a.state.Cursor >= len(a.state.Files) {
		return "", "", false
	}
	file := a.state.Files[a.state.Cursor]
	return file.Name, filepath.Join(a.state.Cwd, file.Name), true
}

func (a *App) gitStatusSummary() string {
	if !a.state.IsGitRepo {
		return "Not inside a git repo"
	}
	return fmt.Sprintf("git:%s conflicts:%d", a.state.GitBranch, len(a.currentGitConflictFiles()))
}

func (a *App) refreshGitPreview() tea.Cmd {
	return a.triggerDebouncedPreview()
}

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

func gitHunk(diffText string, number int) string {
	if number < 1 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(stripANSI(diffText), "\r\n", "\n"), "\n")
	starts := make([]int, 0, 4)
	for i, line := range lines {
		if strings.HasPrefix(line, "@@ ") {
			starts = append(starts, i)
		}
	}
	if number > len(starts) {
		return ""
	}
	start := starts[number-1]
	end := len(lines)
	if number < len(starts) {
		end = starts[number]
	}
	patchLines := make([]string, 0, end-starts[0])
	patchLines = append(patchLines, lines[:starts[0]]...)
	patchLines = append(patchLines, lines[start:end]...)
	return strings.Join(patchLines, "\n") + "\n"
}

func applyGitPatch(ctx context.Context, dir, patch string, reverse bool) error {
	if strings.TrimSpace(patch) == "" {
		return fmt.Errorf("empty diff hunk")
	}
	args := []string{"apply", "--cached"}
	if reverse {
		args = append(args, "-R")
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewBufferString(patch)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git apply: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func applySelectedGitChange(ctx context.Context, cwd, name string, stage bool, hunkNumber int) error {
	verb := "unstage"
	if stage {
		verb = "stage"
	}
	if hunkNumber > 0 {
		// The visible preview may be stale or show the other side of a mixed
		// staged/unstaged file. Fetch the exact patch this operation edits.
		diff, err := fs.GetGitDiffContext(ctx, cwd, name, !stage)
		if err != nil {
			return fmt.Errorf("cannot read %s diff for %q: %w", verb, name, err)
		}
		patch := gitHunk(diff, hunkNumber)
		if patch == "" {
			return fmt.Errorf("cannot %s hunk %d: diff has no matching hunk for %q", verb, hunkNumber, name)
		}
		if err := applyGitPatch(ctx, cwd, patch, !stage); err != nil {
			return fmt.Errorf("cannot %s hunk %d in %q: %w", verb, hunkNumber, name, err)
		}
		return nil
	}
	if stage {
		return fs.StagePathContext(ctx, cwd, name)
	}
	return fs.UnstagePathContext(ctx, cwd, name)
}

func (a *App) currentGitConflictFiles() []string {
	if len(a.state.GitConflicts) > 0 {
		return append([]string(nil), a.state.GitConflicts...)
	}
	conflicts := make([]string, 0)
	for name, code := range a.state.GitStatus {
		if isConflictCode(code) {
			conflicts = append(conflicts, name)
		}
	}
	return conflicts
}

func (a *App) setConfirmation(prompt string, tier models.ConfirmTier, required string, destructor func() error) {
	a.state.ConfirmDetails = nil
	a.state.ConfirmOffset = 0
	a.state.ConfirmAction = prompt
	a.state.ConfirmTier = tier
	a.state.ConfirmRequired = required
	a.state.ConfirmInput = ""
	a.state.ConfirmDestructor = destructor
	a.state.Mode = models.ModeNormal
	a.state.Message = prompt
}

func (a *App) acceptConfirmation() (tea.Model, tea.Cmd) {
	action := a.state.ConfirmAction
	err := a.state.ConfirmDestructor()
	if err != nil {
		a.state.Message = "Failed: " + err.Error()
		if len(a.macroPlayQueue) > 0 {
			a.macroPlayQueue = nil
			a.state.Message += " · macro stopped"
		}
	} else {
		a.state.Message = "Done: " + action
	}
	a.clearConfirmation()
	pending := a.confirmCmd
	a.confirmCmd = nil
	if pending != nil {
		return a, pending
	}
	return a, a.reloadDir()
}

func (a *App) cancelConfirmation() (tea.Model, tea.Cmd) {
	a.confirmCmd = nil
	a.state.Message = "Canceled"
	if len(a.macroPlayQueue) > 0 {
		a.macroPlayQueue = nil
		a.state.Message += " · macro stopped"
	}
	a.clearConfirmation()
	return a, nil
}

func (a *App) clearConfirmation() {
	a.state.ConfirmDetails = nil
	a.state.ConfirmOffset = 0
	a.state.ConfirmAction = ""
	a.state.ConfirmDestructor = nil
	a.state.ConfirmInput = ""
	a.state.ConfirmRequired = ""
	a.state.ConfirmTier = models.ConfirmTierLow
	a.state.Mode = models.ModeNormal
	a.state.Command = ""
}

func (a *App) hasDirtyGitState() bool {
	return len(a.state.GitStatus) > 0
}

func (a *App) enterGitConflictMode() tea.Cmd {
	if !a.state.IsGitRepo {
		a.state.Message = "Not inside a git repo"
		return nil
	}
	conflicts := a.currentGitConflictFiles()
	if len(conflicts) == 0 {
		a.state.Message = "No merge conflicts detected"
		return nil
	}
	a.state.GitConflicts = conflicts
	a.state.GitConflictCursor = 0
	a.state.Mode = models.ModeGitConflict
	a.state.Message = fmt.Sprintf("Conflict mode: %d files", len(conflicts))
	return nil
}

func (a *App) jumpToConflict(index int) tea.Cmd {
	if index < 0 || index >= len(a.state.GitConflicts) {
		return nil
	}
	target := a.state.GitConflicts[index]
	for i, file := range a.state.Files {
		if file.Name == target {
			a.state.Cursor = i
			if a.state.Cursor < a.state.Offset {
				a.state.Offset = a.state.Cursor
			}
			pageSize := fileListPageSize(a.state)
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
			a.state.Mode = models.ModeNormal
			a.state.Message = "Jumped to conflict: " + target
			return a.triggerDebouncedPreview()
		}
	}
	if filepath.IsAbs(target) || strings.ContainsRune(target, 0) {
		a.state.Message = "Cannot open conflict: invalid relative path"
		return nil
	}
	relative := filepath.Clean(filepath.FromSlash(target))
	if relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		a.state.Message = "Cannot open conflict: path escapes the current directory"
		return nil
	}
	currentDir, err := filepath.Abs(a.state.Cwd)
	if err != nil {
		a.state.Message = "Cannot open conflict: " + err.Error()
		return nil
	}
	conflictPath := filepath.Join(currentDir, relative)
	parent := filepath.Dir(conflictPath)
	parentRelative, err := filepath.Rel(currentDir, parent)
	if err != nil || parentRelative == ".." || strings.HasPrefix(parentRelative, ".."+string(filepath.Separator)) {
		a.state.Message = "Cannot open conflict: path escapes the current directory"
		return nil
	}
	a.state.Message = "Opening conflict…"
	return a.loadDirectory(parent, &directoryNavigation{
		Target:      parent,
		Source:      a.captureHistory(),
		Select:      filepath.Base(conflictPath),
		NormalMode:  true,
		ErrorPrefix: "Conflict unavailable: ",
	})
}

func (a *App) jumpToGitChange(index int) tea.Cmd {
	if index < 0 || index >= len(a.state.GitChanges) || a.state.GitRepoRoot == "" {
		return nil
	}
	change := a.state.GitChanges[index]
	if filepath.IsAbs(change.Path) || strings.ContainsRune(change.Path, 0) {
		a.state.Message = "Cannot open Git change: invalid relative path"
		return nil
	}
	relative := filepath.Clean(filepath.FromSlash(change.Path))
	if relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		a.state.Message = "Cannot open Git change: path escapes the worktree"
		return nil
	}
	root, err := filepath.Abs(a.state.GitRepoRoot)
	if err != nil {
		a.state.Message = "Cannot open Git change: " + err.Error()
		return nil
	}
	path := filepath.Join(root, relative)
	parent := filepath.Dir(path)
	deleted := strings.Contains(change.Status, "D")
	if deleted {
		// Deleted paths cannot be selected from a directory listing. If Git
		// reports a removed directory tree, walk up to the nearest directory
		// that still exists so Enter remains useful for every listed path.
		for {
			if info, statErr := os.Stat(parent); statErr == nil && info.IsDir() {
				break
			}
			if filepath.Clean(parent) == filepath.Clean(root) {
				break
			}
			parent = filepath.Dir(parent)
		}
	}
	relativeParent, err := filepath.Rel(root, parent)
	if err != nil || relativeParent == ".." || strings.HasPrefix(relativeParent, ".."+string(filepath.Separator)) {
		a.state.Message = "Cannot open Git change: path escapes the worktree"
		return nil
	}
	if !deleted && filepath.Clean(parent) == filepath.Clean(a.state.Cwd) {
		for i, file := range a.state.Files {
			if file.Name == filepath.Base(path) {
				a.state.Cursor = i
				a.state.Mode = models.ModeNormal
				a.state.Message = "Jumped to Git change"
				return a.triggerDebouncedPreview()
			}
		}
	}
	a.state.Message = "Opening Git change…"
	targetName := filepath.Base(path)
	errorPrefix := "Git change unavailable: "
	if deleted {
		a.state.Message = "Showing directory for deleted Git path…"
		targetName = ""
		errorPrefix = ""
	}
	return a.loadDirectory(parent, &directoryNavigation{
		Target:      parent,
		Source:      a.captureHistory(),
		Select:      targetName,
		ShowHidden:  !deleted && strings.HasPrefix(filepath.Base(path), "."),
		NormalMode:  true,
		ErrorPrefix: errorPrefix,
	})
}

func (a *App) openSelectedExternally() tea.Cmd {
	name, path, ok := a.selectedFilePath()
	if !ok {
		a.state.Message = "Nothing selected"
		return nil
	}
	selectHook := tea.Cmd(nil)
	if a.extensions != nil {
		selectHook = a.extensions.notify("on-select", map[string]any{"event": "on-select", "cwd": a.state.Cwd, "path": path, "name": name})
	}
	if a.state.IsGitRepo && a.state.PreviewDiffText != "" {
		return tea.Batch(selectHook, a.openGitDiffTool())
	}
	return tea.Batch(selectHook, a.openPathExternally(path))
}

func (a *App) openPathExternally(path string) tea.Cmd {
	cmd, configured, err := a.externalOpenCommand(path)
	if err != nil {
		a.state.Message = "Invalid editor command: " + err.Error()
		return nil
	}
	if configured {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return err
		}
		if configured {
			a.state.Message = "Opened with configured command"
		} else {
			a.state.Message = "Opened externally"
		}
		return nil
	})
}

func (a *App) externalOpenCommand(path string) (*exec.Cmd, bool, error) {
	var openers []config.OpenerConfig
	if a.extensions != nil {
		openers = a.extensions.openers
	}
	return externalFileOpenCommandWithOpeners(os.Getenv("VISUAL"), os.Getenv("EDITOR"), path, openers)
}

func externalFileOpenCommand(visual, editor, path string) (*exec.Cmd, bool, error) {
	return externalFileOpenCommandWithOpeners(visual, editor, path, nil)
}

func externalFileOpenCommandWithOpeners(visual, editor, path string, openers []config.OpenerConfig) (*exec.Cmd, bool, error) {
	if cmd, ok := configuredOpenerCommand(openers, path); ok {
		return cmd, true, nil
	}
	cmd, configured, err := configuredEditorCommand(visual, editor, path)
	if err != nil || configured {
		return cmd, configured, err
	}
	return newExternalOpenCommand(path), false, nil
}

func configuredOpenerCommand(openers []config.OpenerConfig, path string) (*exec.Cmd, bool) {
	name := filepath.Base(path)
	foldedName := strings.ToLower(name)
	for _, opener := range openers {
		matches := false
		for _, openerName := range opener.Names {
			if strings.EqualFold(name, openerName) {
				matches = true
				break
			}
		}
		if !matches {
			for _, extension := range opener.Extensions {
				extension = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
				if extension == "*" || strings.HasSuffix(foldedName, "."+extension) {
					matches = true
					break
				}
			}
		}
		if !matches {
			continue
		}

		args := make([]string, len(opener.Args))
		hasFile := false
		for i, arg := range opener.Args {
			if strings.Contains(arg, "{file}") {
				hasFile = true
			}
			arg = strings.ReplaceAll(arg, "{file}", path)
			arg = strings.ReplaceAll(arg, "{name}", name)
			arg = strings.ReplaceAll(arg, "{dir}", filepath.Dir(path))
			args[i] = arg
		}
		if !hasFile {
			args = append(args, path)
		}
		return exec.Command(opener.Command, args...), true
	}
	return nil, false
}

func directFileOpenCommand(commandAndArgs []string, path string) (*exec.Cmd, error) {
	if len(commandAndArgs) == 0 || strings.TrimSpace(commandAndArgs[0]) == "" {
		return nil, fmt.Errorf("program name is empty")
	}
	for _, arg := range commandAndArgs {
		if strings.ContainsRune(arg, '\x00') {
			return nil, fmt.Errorf("program arguments cannot contain NUL bytes")
		}
	}
	args := append([]string(nil), commandAndArgs[1:]...)
	args = append(args, path)
	return exec.Command(commandAndArgs[0], args...), nil
}

func configuredEditorCommand(visual, editor, path string) (*exec.Cmd, bool, error) {
	commandLine := visual
	if strings.TrimSpace(commandLine) == "" {
		commandLine = editor
	}
	if strings.TrimSpace(commandLine) == "" {
		return nil, false, nil
	}
	parts, err := util.SplitCommandLine(commandLine)
	if err != nil {
		return nil, false, err
	}
	if len(parts) == 0 || parts[0] == "" {
		return nil, false, fmt.Errorf("command name is empty")
	}
	args := append([]string(nil), parts[1:]...)
	args = append(args, path)
	return exec.Command(parts[0], args...), true, nil
}

func (a *App) confirmGitBranchSwitch(prompt, branch, startPoint string, create bool) tea.Cmd {
	if !a.state.IsGitRepo {
		a.state.Message = "Not inside a git repo"
		return nil
	}
	cwd := a.state.Cwd
	action := "Switched to branch " + branch
	pendingMessage := "Switching to branch " + branch + "…"
	if create {
		action = "Created branch " + branch
		pendingMessage = "Creating branch " + branch + "…"
	}
	start := func() tea.Cmd {
		a.state.Message = pendingMessage
		return changeGitBranchCmd(cwd, branch, startPoint, create, action)
	}
	if !a.hasDirtyGitState() {
		return start()
	}
	a.setConfirmation(prompt, models.ConfirmTierMedium, "yes", func() error {
		a.confirmCmd = start()
		return nil
	})
	return nil
}

func (a *App) openGitDiffTool() tea.Cmd {
	name, _, ok := a.selectedFilePath()
	if !ok {
		a.state.Message = "Nothing selected"
		return nil
	}
	cmd := exec.Command("git", "difftool", "--no-prompt", "--", name)
	cmd.Dir = a.state.Cwd
	a.state.Message = "Opening diff tool…"
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return err
		}
		a.state.Message = "Opened diff tool"
		return nil
	})
}

func (a *App) stageSelectedFile(stage bool) tea.Cmd {
	return a.stageSelectedGitChange(stage, 0)
}

func (a *App) stageSelectedHunk(stage bool, hunkNumber int) tea.Cmd {
	return a.stageSelectedGitChange(stage, hunkNumber)
}

func (a *App) stageSelectedGitChange(stage bool, hunkNumber int) tea.Cmd {
	name, _, ok := a.selectedFilePath()
	if !ok {
		a.state.Message = "Nothing selected"
		return nil
	}
	if hunkNumber > 0 && a.state.Files[a.state.Cursor].IsDir {
		a.state.Message = "Git hunk actions require a file selection"
		return nil
	}
	cwd := a.state.Cwd
	action := "Unstaged " + name
	pending := "Unstaging " + name + "…"
	if hunkNumber > 0 {
		action = fmt.Sprintf("Unstaged diff hunk %d in %s", hunkNumber, name)
		pending = fmt.Sprintf("Unstaging diff hunk %d in %s…", hunkNumber, name)
	}
	if stage {
		action = "Staged " + name
		pending = "Staging " + name + "…"
		if hunkNumber > 0 {
			action = fmt.Sprintf("Staged diff hunk %d in %s", hunkNumber, name)
			pending = fmt.Sprintf("Staging diff hunk %d in %s…", hunkNumber, name)
		} else {
			action = "Staged " + name
			pending = "Staging " + name + "…"
		}
	}
	return a.startFileMutation(action, pending, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		return applySelectedGitChange(ctx, cwd, name, stage, hunkNumber)
	})
}
