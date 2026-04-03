package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/file_explorer/internal/fs"
	"github.com/gaikwadyash905/file_explorer/internal/models"
)

// Parse commands like :cp, :mv, :rename, :view, :fzf

func (a *App) runCommand(cmdStr string) (tea.Model, tea.Cmd) {
	parts := strings.Fields(cmdStr)
	if len(parts) == 0 {
		return a, nil
	}

	cmd := parts[0]

	if strings.HasPrefix(cmdStr, "!") {
		shellCmdLine := strings.TrimSpace(cmdStr[1:])
		if shellCmdLine == "" {
			return a, nil
		}
		c := exec.Command("sh", "-c", shellCmdLine)
		c.Dir = a.state.Cwd
		return a, tea.ExecProcess(c, func(err error) tea.Msg {
			if err != nil {
				return fmt.Errorf("Command failed: %v", err)
			}
			files, err := fs.ListDir(a.state.Cwd)
			if err != nil {
				return err
			}
			return files
		})
	}

	switch cmd {
	case "cd":
		if len(parts) < 2 {
			return a, nil
		}
		target := parts[1]

		// Handle ~ expansion
		if strings.HasPrefix(target, "~") {
			home, err := os.UserHomeDir()
			if err == nil {
				target = filepath.Join(home, target[1:])
			}
		}

		// Resolve relative paths
		if !filepath.IsAbs(target) {
			target = filepath.Join(a.state.Cwd, target)
		}
		target = filepath.Clean(target)

		// Verify it exists and is a dir
		info, err := os.Stat(target)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if !info.IsDir() {
			return a, func() tea.Msg { return fmt.Errorf("not a directory: %s", target) }
		}

		files, err := fs.ListDir(target)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		// Push history
		a.history = append(a.history, HistoryItem{
			Cwd:    a.state.Cwd,
			Cursor: a.state.Cursor,
		})

		a.state.Cwd = target
		a.state.AllFiles = files
		a.state.Search = ""
		a.applySearch()
		a.state.Cursor = 0
		return a, nil

	case "cp":
		if len(parts) < 3 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :cp <source> <dest>") }
		}
		src := parts[1]
		dst := parts[2]
		if !filepath.IsAbs(src) {
			src = filepath.Join(a.state.Cwd, src)
		}
		if !filepath.IsAbs(dst) {
			dst = filepath.Join(a.state.Cwd, dst)
		}
		err := fs.Copy(src, dst)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "mv":
		if len(parts) < 3 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :mv <source> <dest>") }
		}
		src := parts[1]
		dst := parts[2]
		if !filepath.IsAbs(src) {
			src = filepath.Join(a.state.Cwd, src)
		}
		if !filepath.IsAbs(dst) {
			dst = filepath.Join(a.state.Cwd, dst)
		}
		err := fs.Move(src, dst)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "del":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :del <file>") }
		}
		target := parts[1]
		if !filepath.IsAbs(target) {
			target = filepath.Join(a.state.Cwd, target)
		}

		a.state.ConfirmAction = fmt.Sprintf("Move %s to trash? [y/N]", filepath.Base(target))
		a.state.ConfirmDestructor = func() error {
			return fs.Delete(target)
		}
		return a, nil

	case "pdel":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :pdel <file>") }
		}
		target := parts[1]
		if !filepath.IsAbs(target) {
			target = filepath.Join(a.state.Cwd, target)
		}

		a.state.ConfirmAction = fmt.Sprintf("PERMANENTLY delete %s? [y/N]", filepath.Base(target))
		a.state.ConfirmDestructor = func() error {
			return fs.PermanentDelete(target)
		}
		return a, nil

	case "rename":
		if len(parts) < 3 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :rename <old> <new>") }
		}
		oldName := parts[1]
		newName := parts[2]
		src := filepath.Join(a.state.Cwd, oldName)
		err := fs.Rename(src, newName)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "view":
		if len(parts) == 1 {
			a.state.ShowPreview = !a.state.ShowPreview
			return a, a.updatePreview()
		}
		target := parts[1]
		if !filepath.IsAbs(target) {
			target = filepath.Join(a.state.Cwd, target)
		}
		// Use xdg-open to view file
		c := exec.Command("xdg-open", target)
		return a, tea.ExecProcess(c, func(err error) tea.Msg {
			return err
		})
	case "fzf":
		a.state.Mode = models.ModeFZF
		a.state.FzfQuery = ""
		a.updateFzf()
		return a, nil
	case "drives", "mounts":
		return a, a.openMounts()
	case "q", "quit":
		return a, tea.Quit
	default:
		// Show error in status bar
		return a, func() tea.Msg {
			return fmt.Errorf("unknown command: %s. Use !<cmd> for shell", cmd)
		}
	}
}

func (a *App) reloadDir() tea.Cmd {
	return func() tea.Msg {
		files, err := fs.ListDir(a.state.Cwd)
		if err != nil {
			return err
		}
		return files
	}
}

func (a *App) autocompleteCommand() {
	cmdStr := a.state.Command
	isShell := strings.HasPrefix(cmdStr, ":!")
	if !strings.HasPrefix(cmdStr, ":") {
		return
	}

	prefixLen := 1
	if isShell {
		prefixLen = 2
	}

	input := cmdStr[prefixLen:]
	hasTrailingSpace := strings.HasSuffix(input, " ")

	// If empty or just space, nothing to do
	if strings.TrimSpace(input) == "" {
		return
	}

	parts := strings.Fields(input)
	if len(parts) == 0 {
		return
	}

	cmd := parts[0]

	if !isShell {
		switch cmd {
		case "cd", "cp", "mv", "del", "pdel", "drives", "mounts":
			// OK
		default:
			return
		}
	}

	// Determine partial
	var partial string
	completingCommand := false

	if len(parts) == 1 && !hasTrailingSpace {
		completingCommand = true
		partial = parts[0]
	} else {
		if hasTrailingSpace {
			partial = ""
		} else {
			partial = parts[len(parts)-1]
		}
	}

	if isShell && completingCommand {
		matches := completeFromPath(partial)
		if len(matches) > 0 {
			completion := matches[0]
			a.state.Command = cmdStr[:prefixLen] + completion
			if completion == partial {
				a.state.Command += " "
			}
		}
		return
	}

	if !isShell && completingCommand {
		a.state.Command += " "
		return
	}

	// Resolve dir and base
	dir := a.state.Cwd
	base := ""

	// Handle ~
	expandedPartial := partial
	if strings.HasPrefix(partial, "~") {
		home, _ := os.UserHomeDir()
		if partial == "~" {
			expandedPartial = home
		} else if strings.HasPrefix(partial, "~/") {
			expandedPartial = filepath.Join(home, partial[2:])
		}
	}

	if expandedPartial != "" {
		if strings.HasSuffix(partial, string(filepath.Separator)) {
			if filepath.IsAbs(expandedPartial) {
				dir = expandedPartial
			} else {
				dir = filepath.Join(a.state.Cwd, expandedPartial)
			}
			base = ""
		} else {
			if filepath.IsAbs(expandedPartial) {
				dir = filepath.Dir(expandedPartial)
			} else {
				dir = filepath.Join(a.state.Cwd, filepath.Dir(expandedPartial))
			}
			base = filepath.Base(expandedPartial)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, base) {
			if cmd == "cd" && !e.IsDir() {
				continue
			}
			matches = append(matches, name)
		}
	}

	if len(matches) == 0 {
		return
	}

	// Pick first match
	completion := matches[0]

	// Construct new arg
	var newArg string

	dirPart := ""
	lastSep := strings.LastIndex(partial, string(filepath.Separator))
	if lastSep != -1 {
		dirPart = partial[:lastSep+1]
	}
	newArg = dirPart + completion

	// Add slash if dir
	fullPath := filepath.Join(dir, completion)
	info, err := os.Stat(fullPath)
	if err == nil && info.IsDir() {
		newArg += string(filepath.Separator)
	}

	// Replace in command
	if hasTrailingSpace {
		a.state.Command += newArg
	} else {
		a.state.Command = a.state.Command[:len(a.state.Command)-len(partial)]
		a.state.Command += newArg
	}
}

func completeFromPath(prefix string) []string {
	path := os.Getenv("PATH")
	dirs := filepath.SplitList(path)
	var matches []string
	seen := make(map[string]bool)

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, prefix) {
				// Check if executable
				info, err := e.Info()
				if err == nil && info.Mode()&0111 != 0 {
					if !seen[name] {
						matches = append(matches, name)
						seen[name] = true
					}
				}
			}
		}
	}
	return matches
}
