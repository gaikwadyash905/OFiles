package ui

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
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

func firstGitHunk(diffText string) string {
	diffText = stripANSI(diffText)
	lines := strings.Split(diffText, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "@@ ") {
			start = i
			break
		}
	}
	if start == -1 {
		return ""
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "@@ ") {
			end = i
			break
		}
	}
	return strings.Join(lines[:end], "\n")
}

func applyGitPatch(dir, patch string, reverse bool) error {
	if strings.TrimSpace(patch) == "" {
		return fmt.Errorf("empty diff hunk")
	}
	args := []string{"apply", "--cached"}
	if reverse {
		args = append(args, "-R")
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewBufferString(patch)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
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
	a.state.ConfirmAction = prompt
	a.state.ConfirmTier = tier
	a.state.ConfirmRequired = required
	a.state.ConfirmInput = ""
	a.state.ConfirmDestructor = destructor
	a.state.Mode = models.ModeNormal
	a.state.Message = prompt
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
			pageSize := a.state.Height - 8
			if pageSize < 1 {
				pageSize = 10
			}
			if a.state.Cursor >= a.state.Offset+pageSize {
				a.state.Offset = a.state.Cursor - pageSize + 1
			}
			a.state.Mode = models.ModeNormal
			a.state.Message = "Jumped to conflict: " + target
			return a.triggerDebouncedPreview()
		}
	}
	a.state.Message = "Conflict file not visible in current directory"
	return nil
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
		if err := fs.OpenGitDiffTool(a.state.Cwd, name); err == nil {
			a.state.Message = "Opened diff tool"
			return selectHook
		}
	}
	editor := os.Getenv("EDITOR")
	if editor != "" {
		parts := strings.Fields(editor)
		if len(parts) > 0 {
			cmd := exec.Command(parts[0], append(parts[1:], path)...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return tea.Batch(selectHook, tea.ExecProcess(cmd, func(err error) tea.Msg {
				if err != nil {
					return err
				}
				a.state.Message = "Opened in editor"
				return nil
			}))
		}
	}
	cmd := exec.Command("xdg-open", path)
	return tea.Batch(selectHook, tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return err
		}
		a.state.Message = "Opened externally"
		return nil
	}))
}

func (a *App) confirmGitBranchSwitch(prompt, branch string, startPoint string) tea.Cmd {
	if !a.state.IsGitRepo {
		a.state.Message = "Not inside a git repo"
		return nil
	}
	if !a.hasDirtyGitState() {
		if startPoint != "" {
			if err := fs.CreateGitBranch(a.state.Cwd, branch, startPoint); err != nil {
				a.state.Message = err.Error()
				return nil
			}
		} else {
			if err := fs.SwitchGitBranch(a.state.Cwd, branch); err != nil {
				a.state.Message = err.Error()
				return nil
			}
		}
		a.state.Message = prompt
		return a.reloadDir()
	}
	a.setConfirmation(prompt, models.ConfirmTierMedium, "yes", func() error {
		if startPoint != "" {
			return fs.CreateGitBranch(a.state.Cwd, branch, startPoint)
		}
		return fs.SwitchGitBranch(a.state.Cwd, branch)
	})
	return nil
}

func (a *App) openGitDiffTool() error {
	name, _, ok := a.selectedFilePath()
	if !ok {
		return fmt.Errorf("nothing selected")
	}
	return fs.OpenGitDiffTool(a.state.Cwd, name)
}

func (a *App) stageCurrentSelection() error {
	name, _, ok := a.selectedFilePath()
	if !ok {
		return fmt.Errorf("nothing selected")
	}
	if strings.TrimSpace(a.state.PreviewDiffText) != "" {
		if err := applyGitPatch(a.state.Cwd, firstGitHunk(a.state.PreviewDiffText), false); err == nil {
			return nil
		}
	}
	return fs.StagePath(a.state.Cwd, name)
}

func (a *App) unstageCurrentSelection() error {
	name, _, ok := a.selectedFilePath()
	if !ok {
		return fmt.Errorf("nothing selected")
	}
	if strings.TrimSpace(a.state.PreviewDiffText) != "" {
		if err := applyGitPatch(a.state.Cwd, firstGitHunk(a.state.PreviewDiffText), true); err == nil {
			return nil
		}
	}
	return fs.UnstagePath(a.state.Cwd, name)
}

func (a *App) stageSelectedFile(stage bool) tea.Cmd {
	name, _, ok := a.selectedFilePath()
	if !ok {
		a.state.Message = "Nothing selected"
		return nil
	}
	var err error
	if stage {
		err = fs.StagePath(a.state.Cwd, name)
	} else {
		err = fs.UnstagePath(a.state.Cwd, name)
	}
	if err != nil {
		a.state.Message = err.Error()
		return nil
	}
	a.state.Message = map[bool]string{true: "Staged " + name, false: "Unstaged " + name}[stage]
	return a.reloadDir()
}
