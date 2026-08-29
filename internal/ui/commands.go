package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

// Parse commands like :cp, :mv, :rename, :view, :fzf

func (a *App) runCommand(cmdStr string) (tea.Model, tea.Cmd) {
	trimmed := strings.TrimSpace(cmdStr)
	if strings.HasPrefix(trimmed, "!") {
		shellCmdLine := strings.TrimSpace(trimmed[1:])
		if shellCmdLine == "" {
			return a, nil
		}
		return a, func() tea.Msg {
			c := exec.Command("sh", "-c", shellCmdLine)
			c.Dir = a.state.Cwd
			output, err := c.CombinedOutput()
			return ShellOutputMsg{Command: shellCmdLine, Output: string(output), Err: err}
		}
	}
	a.lastFileAction = nil
	a.lastCommand = trimmed

	parts, err := parseCommandArgs(trimmed)
	if err != nil {
		return a, func() tea.Msg { return err }
	}
	if len(parts) == 0 {
		return a, nil
	}

	cmd := strings.TrimPrefix(parts[0], ":")
	parts[0] = cmd
	parts = normalizeCommandArgs(cmd, parts)

	if a.state.IsMacroRecording && !(cmd == "macro" && len(parts) > 1 && parts[1] == "stop") {
		a.state.MacroRecordedCommands = append(a.state.MacroRecordedCommands, trimmed)
	}

	switch cmd {
	case "gs", "git-status":
		a.state.Message = a.gitStatusSummary()
		return a, a.refreshGitPreview()

	case "ga", "git-add":
		if err := a.stageCurrentSelection(); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "ghs", "git-stage-hunk":
		if err := a.stageCurrentSelection(); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "gu", "git-unstage":
		if err := a.unstageCurrentSelection(); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "ghu", "git-unstage-hunk":
		if err := a.unstageCurrentSelection(); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "gopen", "git-open":
		return a, a.openSelectedExternally()

	case "gconflicts", "git-conflicts":
		return a, a.enterGitConflictMode()

	case "gbr", "git-branch":
		branches, err := fs.ListGitBranches(a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(branches) == 0 {
			a.state.Message = "No branches found"
			return a, nil
		}
		a.state.Message = "Branches: " + strings.Join(branches, ", ")
		return a, nil

	case "gco", "git-switch":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :gco <branch>") }
		}
		return a, a.confirmGitBranchSwitch("Switch to branch "+parts[1]+"?", parts[1], "")

	case "gcb", "git-create":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :gcb <branch> [start-point]") }
		}
		startPoint := ""
		if len(parts) > 2 {
			startPoint = parts[2]
		}
		return a, a.confirmGitBranchSwitch("Create branch "+parts[1]+"?", parts[1], startPoint)

	case "gd", "git-difftool":
		if err := a.openGitDiffTool(); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, nil

	case "cd":
		if len(parts) < 2 {
			return a, nil
		}

		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		// Verify it exists and is a dir
		isDir, err := util.IsDirectory(target)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if !isDir {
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
		a.clearForwardHistory()

		a.state.Cwd = target
		a.state.AllFiles = files
		a.state.Search = ""
		a.applySearch()
		a.state.Cursor = 0
		if a.extensions != nil {
			return a, tea.Batch(a.extensions.notify("on-enter-dir", map[string]any{"event": "on-enter-dir", "cwd": a.state.Cwd, "path": target, "name": filepath.Base(target)}))
		}
		return a, nil

	case "cp":
		opts, operands, err := parseFileOpArgs(parts[1:], fileOpOptionsFromConfig(a.fileOps))
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(operands) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :cp [options] <source> <dest>") }
		}
		src, err := util.ResolvePath(operands[0], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		dst, err := util.ResolvePath(operands[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		dst, err = util.IfDirAppendBase(src, dst)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		items := []jobItem{{src: src, dst: dst}}
		start := func() tea.Cmd {
			if a.extensions != nil {
				return a.extensions.requestBeforeCopy("copy", items, opts, map[string]any{"event": "before-copy", "cwd": a.state.Cwd, "src": src, "dst": dst})
			}
			job, cmd := startJobWithTargets("copy", items, opts)
			if job == nil || cmd == nil {
				a.state.Message = "Nothing to copy"
				return nil
			}
			a.state.Jobs = append(a.state.Jobs, job)
			if opts.DryRun {
				a.state.Message = "Started dry-run copy"
			} else {
				a.state.Message = "Started background copy"
			}
			return cmd
		}
		return a, a.confirmOverwrite("copy", items, opts, start)

	case "mv":
		opts, operands, err := parseFileOpArgs(parts[1:], fileOpOptionsFromConfig(a.fileOps))
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(operands) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :mv [options] <source> <dest>") }
		}
		src, err := util.ResolvePath(operands[0], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		dst, err := util.ResolvePath(operands[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		dst, err = util.IfDirAppendBase(src, dst)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		items := []jobItem{{src: src, dst: dst}}
		start := func() tea.Cmd {
			if a.extensions != nil {
				return a.extensions.requestBeforeCopy("move", items, opts, map[string]any{"event": "before-copy", "cwd": a.state.Cwd, "src": src, "dst": dst})
			}
			job, cmd := startJobWithTargets("move", items, opts)
			if job == nil || cmd == nil {
				a.state.Message = "Nothing to move"
				return nil
			}
			a.state.Jobs = append(a.state.Jobs, job)
			if opts.DryRun {
				a.state.Message = "Started dry-run move"
			} else {
				a.state.Message = "Started background move"
			}
			return cmd
		}
		return a, a.confirmOverwrite("move", items, opts, start)

	case "del":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :del <file>") }
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		a.setConfirmation(fmt.Sprintf("Move %s to trash?", filepath.Base(target)), models.ConfirmTierLow, "", func() error {
			return fs.Delete(target)
		})
		return a, nil

	case "pdel":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :pdel <file>") }
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		a.setConfirmation(fmt.Sprintf("Permanently delete %s?", filepath.Base(target)), models.ConfirmTierHigh, "DELETE", func() error {
			return fs.PermanentDelete(target)
		})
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

	case "N", "n":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :N <path> [path...]") }
		}
		items, err := expandCreateItems(parts[1:])
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if err := createItems(a.state.Cwd, items); err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.reloadDir()

	case "mkdir":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :mkdir <path> [path...] ") }
		}
		resolvedPaths, err := util.ResolveMultiplePaths(parts[1:], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		for _, target := range resolvedPaths {
			if err := fs.CreateDir(target); err != nil {
				return a, func() tea.Msg { return err }
			}
		}
		return a, a.reloadDir()

	case "touch":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :touch <path> [path...] ") }
		}
		resolvedPaths, err := util.ResolveMultiplePaths(parts[1:], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		for _, target := range resolvedPaths {
			if err := fs.CreateFile(target); err != nil {
				return a, func() tea.Msg { return err }
			}
		}
		return a, a.reloadDir()

	case "view":
		if len(parts) == 1 {
			a.state.ShowPreview = !a.state.ShowPreview
			return a, a.startPreviewUpdate()
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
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
	case "w", "write":
		a.saveRuntimeConfig()
		a.state.Message = "Saved runtime config"
		return a, nil
	case "wq", "x":
		a.saveRuntimeConfig()
		return a, tea.Quit
	case "q", "quit", "q!":
		return a, tea.Quit
	case "h", "help":
		a.showKeyHelp = !a.showKeyHelp
		return a, nil
	case "vs", "sp":
		a.state.ShowPreview = !a.state.ShowPreview
		return a, a.startPreviewUpdate()
	case "e", "edit":
		if len(parts) > 1 {
			target, err := util.ResolvePath(parts[1], a.state.Cwd)
			if err != nil {
				return a, func() tea.Msg { return err }
			}
			c := exec.Command("xdg-open", target)
			return a, tea.ExecProcess(c, func(err error) tea.Msg { return err })
		}
		return a, a.openSelectedExternally()
	case "set":
		if len(parts) > 1 {
			opt := parts[1]
			switch opt {
			case "hidden":
				a.state.ShowHidden = true
				a.applySearch()
			case "nohidden":
				a.state.ShowHidden = false
				a.applySearch()
			case "icons":
				a.state.ShowIcons = true
			case "noicons":
				a.state.ShowIcons = false
			default:
				if strings.HasPrefix(opt, "sort=") {
					a.state.SortMode = strings.TrimPrefix(opt, "sort=")
					a.applySearch()
				} else {
					a.state.Message = "Unknown option: " + opt
				}
			}
		}
		return a, nil

	case "macro":
		if len(parts) < 2 {
			return a, func() tea.Msg {
				return fmt.Errorf("usage: :macro record|play|list|delete <name>")
			}
		}

		action := parts[1]
		switch action {
		case "record":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :macro record <name>")
				}
			}
			name := parts[2]
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			a.state.IsMacroRecording = true
			a.state.MacroRecordingName = name
			a.state.MacroRecordedCommands = []string{}
			a.state.Message = fmt.Sprintf("Recording macro '%s'. Enter commands. Type ':macro stop' to finish.", name)
			return a, nil

		case "stop":
			if !a.state.IsMacroRecording {
				return a, func() tea.Msg {
					return fmt.Errorf("not recording")
				}
			}
			name := a.state.MacroRecordingName
			commands := a.state.MacroRecordedCommands
			a.state.IsMacroRecording = false
			a.state.MacroRecordingName = ""
			a.state.MacroRecordedCommands = []string{}

			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			if err := a.macroStore.RecordMacro(name, commands, ""); err != nil {
				return a, func() tea.Msg { return err }
			}
			a.state.Message = fmt.Sprintf("Macro '%s' saved with %d commands", name, len(commands))
			return a, nil

		case "play":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :macro play <name>")
				}
			}
			name := parts[2]
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			commands, err := a.macroStore.PlayMacro(name)
			if err != nil {
				return a, func() tea.Msg { return err }
			}

			// Queue up commands to execute
			a.macroPlayQueue = commands
			a.state.Message = fmt.Sprintf("Playing macro '%s' (%d commands)", name, len(commands))
			return a, nil

		case "list":
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}
			macros := a.macroStore.ListMacros()
			if len(macros) == 0 {
				a.state.Message = "No macros defined"
			} else {
				var sb strings.Builder
				sb.WriteString("Macros: ")
				for i, m := range macros {
					if i > 0 {
						sb.WriteString(", ")
					}
					sb.WriteString(m.Name)
				}
				a.state.Message = sb.String()
			}
			return a, nil

		case "delete":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :macro delete <name>")
				}
			}
			name := parts[2]
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			if err := a.macroStore.DeleteMacro(name); err != nil {
				return a, func() tea.Msg { return err }
			}
			a.state.Message = fmt.Sprintf("Macro '%s' deleted", name)
			return a, nil

		default:
			return a, func() tea.Msg {
				return fmt.Errorf("unknown macro action: %s", action)
			}
		}

	case "workflow":
		if len(parts) < 2 {
			return a, func() tea.Msg {
				return fmt.Errorf("usage: :workflow run|define|list|delete <name> [args...]")
			}
		}

		action := parts[1]
		switch action {
		case "run":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :workflow run <name>")
				}
			}
			name := parts[2]
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			commands, err := a.macroStore.ExecuteWorkflow(name)
			if err != nil {
				return a, func() tea.Msg { return err }
			}

			a.macroPlayQueue = commands
			a.state.Message = fmt.Sprintf("Running workflow '%s' (%d commands)", name, len(commands))
			return a, nil

		case "define":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :workflow define <name> <macro1> [macro2] [...]")
				}
			}
			name := parts[2]
			macroNames := parts[3:]

			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			if err := a.macroStore.DefineWorkflow(name, "", macroNames, []string{}); err != nil {
				return a, func() tea.Msg { return err }
			}
			a.state.Message = fmt.Sprintf("Workflow '%s' defined", name)
			return a, nil

		case "list":
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}
			workflows := a.macroStore.ListWorkflows()
			if len(workflows) == 0 {
				a.state.Message = "No workflows defined"
			} else {
				var sb strings.Builder
				sb.WriteString("Workflows: ")
				for i, w := range workflows {
					if i > 0 {
						sb.WriteString(", ")
					}
					sb.WriteString(w.Name)
				}
				a.state.Message = sb.String()
			}
			return a, nil

		case "delete":
			if len(parts) < 3 {
				return a, func() tea.Msg {
					return fmt.Errorf("usage: :workflow delete <name>")
				}
			}
			name := parts[2]
			if a.macroStore == nil {
				var err error
				a.macroStore, err = LoadMacroStore()
				if err != nil {
					return a, func() tea.Msg { return err }
				}
			}

			if err := a.macroStore.DeleteWorkflow(name); err != nil {
				return a, func() tea.Msg { return err }
			}
			a.state.Message = fmt.Sprintf("Workflow '%s' deleted", name)
			return a, nil

		default:
			return a, func() tea.Msg {
				return fmt.Errorf("unknown workflow action: %s", action)
			}
		}

	default:
		// Show error in status bar
		return a, func() tea.Msg {
			return fmt.Errorf("unknown command: %s. Use !<cmd> for shell", cmd)
		}
	}
}

func parseFileOpArgs(args []string, base FileOpOptions) (FileOpOptions, []string, error) {
	opts := base
	operands := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			operands = append(operands, arg)
			continue
		}
		key := arg
		value := ""
		if strings.Contains(arg, "=") {
			parts := strings.SplitN(arg, "=", 2)
			key = parts[0]
			value = parts[1]
		}
		switch key {
		case "--dry-run", "-n":
			opts.DryRun = true
		case "--resume":
			opts.Resume = true
		case "--no-resume":
			opts.Resume = false
		case "--conflict":
			if value == "" {
				i++
				if i >= len(args) {
					return opts, nil, fmt.Errorf("missing value for --conflict")
				}
				value = args[i]
			}
			opts.ConflictPolicy = fs.ConflictPolicy(value)
		case "--buffer":
			if value == "" {
				i++
				if i >= len(args) {
					return opts, nil, fmt.Errorf("missing value for --buffer")
				}
				value = args[i]
			}
			bufferSize, err := strconv.Atoi(value)
			if err != nil || bufferSize <= 0 {
				return opts, nil, fmt.Errorf("invalid buffer size: %s", value)
			}
			opts.BufferSize = bufferSize
		case "--workers":
			if value == "" {
				i++
				if i >= len(args) {
					return opts, nil, fmt.Errorf("missing value for --workers")
				}
				value = args[i]
			}
			workers, err := strconv.Atoi(value)
			if err != nil || workers <= 0 {
				return opts, nil, fmt.Errorf("invalid worker count: %s", value)
			}
			opts.Workers = workers
		case "--retry":
			if value == "" {
				i++
				if i >= len(args) {
					return opts, nil, fmt.Errorf("missing value for --retry")
				}
				value = args[i]
			}
			retryLimit, err := strconv.Atoi(value)
			if err != nil || retryLimit < 0 {
				return opts, nil, fmt.Errorf("invalid retry limit: %s", value)
			}
			opts.RetryLimit = retryLimit
		default:
			operands = append(operands, arg)
		}
	}
	return opts, operands, nil
}

func parseCommandArgs(input string) ([]string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, nil
	}

	var args []string
	var current strings.Builder
	var quote rune
	escaping := false

	flush := func() {
		if current.Len() > 0 {
			args = append(args, current.String())
			current.Reset()
		}
	}

	for _, r := range input {
		if escaping {
			current.WriteRune(r)
			escaping = false
			continue
		}

		if quote == 0 {
			switch r {
			case '\\':
				escaping = true
			case '\'', '"':
				quote = r
			case ' ', '\t', '\n':
				flush()
			default:
				current.WriteRune(r)
			}
			continue
		}

		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				current.WriteRune(r)
			}
			continue
		}

		if r == '"' {
			quote = 0
			continue
		}
		if r == '\\' {
			escaping = true
			continue
		}
		current.WriteRune(r)
	}

	if escaping {
		return nil, fmt.Errorf("unfinished escape in command")
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote in command")
	}
	flush()
	return args, nil
}

func normalizeCommandArgs(cmd string, parts []string) []string {
	if len(parts) <= 2 {
		return parts
	}

	switch cmd {
	case "cd", "del", "pdel", "view":
		return []string{parts[0], strings.Join(parts[1:], " ")}
	case "cp", "mv", "rename":
		return []string{parts[0], strings.Join(parts[1:len(parts)-1], " "), parts[len(parts)-1]}
	default:
		return parts
	}
}

func createItems(cwd string, items []string) error {
	for _, raw := range items {
		if raw == "" {
			continue
		}
		rawSlash := filepath.ToSlash(raw)
		isDir := strings.HasSuffix(rawSlash, "/")
		target := raw
		if isDir {
			target = strings.TrimRight(target, string(filepath.Separator))
			target = strings.TrimRight(target, "/")
		}
		if target == "" || target == "." || target == ".." {
			return fmt.Errorf("invalid path: %s", raw)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(cwd, target)
		}
		target = filepath.Clean(target)
		if isDir {
			if err := fs.CreateDir(target); err != nil {
				return err
			}
		} else {
			if err := fs.CreateFile(target); err != nil {
				return err
			}
		}
	}
	return nil
}

func expandCreateItems(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, nil
	}
	cleaned := make([]string, 0, len(args))
	for _, arg := range args {
		trimmed := strings.TrimSpace(arg)
		if trimmed != "" {
			cleaned = append(cleaned, arg)
		}
	}
	if len(cleaned) == 0 {
		return nil, nil
	}
	joined := strings.TrimSpace(strings.Join(cleaned, " "))
	if joined == "" {
		return nil, nil
	}
	if !strings.Contains(joined, "{") {
		return cleaned, nil
	}
	return expandBraceString(joined)
}

func expandBraceString(input string) ([]string, error) {
	open := findUnescaped(input, '{')
	if open == -1 {
		return []string{input}, nil
	}
	close := findMatchingBrace(input, open)
	if close == -1 {
		return nil, fmt.Errorf("invalid group: missing '}'")
	}

	prefix := input[:open]
	group := input[open+1 : close]
	suffix := input[close+1:]

	options, err := splitGroupOptions(group)
	if err != nil {
		return nil, err
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("invalid group: empty group")
	}

	post, err := expandBraceString(suffix)
	if err != nil {
		return nil, err
	}

	results := make([]string, 0)
	for _, opt := range options {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			continue
		}
		expandedOpt, err := expandBraceString(opt)
		if err != nil {
			return nil, err
		}
		for _, e := range expandedOpt {
			for _, s := range post {
				results = append(results, prefix+e+s)
			}
		}
	}
	return results, nil
}

func splitGroupOptions(group string) ([]string, error) {
	var options []string
	var current strings.Builder
	depth := 0
	lastNonSpace := rune(0)

	flush := func() {
		if current.Len() == 0 {
			return
		}
		options = append(options, current.String())
		current.Reset()
	}

	for _, r := range group {
		switch r {
		case '{':
			if depth == 0 && lastNonSpace == '}' {
				flush()
			}
			depth++
			current.WriteRune(r)
			lastNonSpace = r
		case '}':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("invalid group: unbalanced '}'")
			}
			current.WriteRune(r)
			lastNonSpace = r
		case ',', ' ', '\t', '\n':
			if depth == 0 {
				flush()
				lastNonSpace = 0
			} else {
				current.WriteRune(r)
			}
		default:
			current.WriteRune(r)
			if !isSpaceRune(r) {
				lastNonSpace = r
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("invalid group: unbalanced '{'")
	}
	flush()
	return options, nil
}

func findUnescaped(input string, target rune) int {
	escaping := false
	for i, r := range input {
		if escaping {
			escaping = false
			continue
		}
		if r == '\\' {
			escaping = true
			continue
		}
		if r == target {
			return i
		}
	}
	return -1
}

func findMatchingBrace(input string, open int) int {
	depth := 0
	escaping := false
	for i, r := range input {
		if i < open {
			continue
		}
		if escaping {
			escaping = false
			continue
		}
		if r == '\\' {
			escaping = true
			continue
		}
		switch r {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isSpaceRune(r rune) bool {
	switch r {
	case ' ', '\t', '\n':
		return true
	default:
		return false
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
		case "cd", "cp", "mv", "del", "pdel", "rename", "drives", "mounts", "N", "n":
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
			completion := escapeCommandArg(matches[0])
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
	completion = escapeCommandArg(completion)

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

func escapeCommandArg(value string) string {
	if value == "" {
		return value
	}
	escaped := strings.ReplaceAll(value, "\\", "\\\\")
	escaped = strings.ReplaceAll(escaped, " ", "\\ ")
	return escaped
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
