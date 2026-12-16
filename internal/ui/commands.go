package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

const maxCreateItems = 10_000
const maxCreateBraceDepth = 64

func (a *App) startFileMutation(action, pendingMessage string, run func() error) tea.Cmd {
	return a.startFileMutationWithStaging(action, pendingMessage, "", "", nil, run)
}

// startCreateItemsMutation records newly created paths as copy-style undo
// entries. Undo moves those paths to Trash, preserving any edits made since
// creation and refusing to touch paths whose identity has changed.
func (a *App) startCreateItemsMutation(action, pendingMessage string, items []string) tea.Cmd {
	cwd := a.state.Cwd
	return a.startTrackedCreateMutation(action, pendingMessage, len(items), "some items created", func() ([]string, error) {
		return createItemsTracked(cwd, items)
	})
}

func (a *App) startTrackedCreateMutation(action, pendingMessage string, itemCount int, partialMessage string, create func() ([]string, error)) tea.Cmd {
	cwd := a.state.Cwd
	trackUndo := itemCount <= maxUndoBatchPaths
	var id uint64
	if trackUndo {
		a.undoSequence++
		id = a.undoSequence
	}
	a.state.Message = pendingMessage
	return func() tea.Msg {
		created, err := create()
		result := fileMutationMsg{
			Action: action, Cwd: cwd, Err: err,
			PartialSuccess: len(created) > 0 && err != nil, PartialSuccessMessage: partialMessage,
		}
		if !trackUndo && len(created) > 0 {
			result.UndoRecordWarning = fmt.Sprintf("creation batch exceeded the %d-item undo limit", maxUndoBatchPaths)
			return result
		}
		if len(created) == 0 {
			return result
		}
		record := undoRecord{ID: id, Action: action, Kind: "copy"}
		for _, path := range created {
			info, statErr := os.Lstat(path)
			if statErr != nil {
				result.UndoRecordWarning = fmt.Sprintf("cannot track %s for undo: %v", filepath.Base(path), statErr)
				continue
			}
			record.Moves = append(record.Moves, MovedPath{Source: path, Destination: path})
			record.Sources = append(record.Sources, info)
		}
		if len(record.Moves) > 0 {
			result.UndoRecords = []undoRecord{record}
		}
		return result
	}
}

func touchItemsTracked(cwd string, paths []string) ([]string, error) {
	created := make(map[string]bool)
	for _, raw := range paths {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		target := raw
		if !filepath.IsAbs(target) {
			target = filepath.Join(cwd, target)
		}
		target = filepath.Clean(target)
		_, err := os.Lstat(target)
		if err == nil {
			if err := fs.Touch(target); err != nil {
				return collapseCreatedPaths(created), err
			}
			continue
		}
		if !errors.Is(err, os.ErrNotExist) {
			return collapseCreatedPaths(created), fmt.Errorf("inspect touch target %q: %w", target, err)
		}
		newPaths, err := createItemsTracked(cwd, []string{target})
		for _, path := range newPaths {
			created[path] = true
		}
		if err != nil {
			return collapseCreatedPaths(created), err
		}
	}
	return collapseCreatedPaths(created), nil
}

func (a *App) startFileMutationWithStaging(action, pendingMessage, stagedFrom, stagedTo string, dropStaged []string, run func() error) tea.Cmd {
	return a.startFileMutationWithDetails(action, pendingMessage, stagedFrom, stagedTo, dropStaged, nil, run)
}

func (a *App) startFileMutationWithDetails(action, pendingMessage, stagedFrom, stagedTo string, dropStaged []string, movedPaths []MovedPath, run func() error) tea.Cmd {
	cwd := a.state.Cwd
	moveCount := len(movedPaths)
	if stagedFrom != "" && stagedTo != "" && filepath.Clean(stagedFrom) != filepath.Clean(stagedTo) {
		moveCount++
	}
	var record *undoRecord
	undoWarning := ""
	var forwardMoves []MovedPath
	if moveCount > maxUndoBatchPaths {
		undoWarning = fmt.Sprintf("rename touched more than %d entries", maxUndoBatchPaths)
	} else {
		forwardMoves = make([]MovedPath, 0, moveCount)
		if stagedFrom != "" && stagedTo != "" && filepath.Clean(stagedFrom) != filepath.Clean(stagedTo) {
			forwardMoves = append(forwardMoves, MovedPath{Source: stagedFrom, Destination: stagedTo})
		}
		forwardMoves = append(forwardMoves, movedPaths...)
		if len(forwardMoves) > 0 {
			a.undoSequence++
			record = &undoRecord{ID: a.undoSequence, Action: action, Kind: "rename", Moves: append([]MovedPath(nil), forwardMoves...)}
		}
	}
	a.state.Message = pendingMessage
	return func() tea.Msg {
		err := run()
		warning := undoWarning
		if err == nil && record != nil {
			record.Sources, err = captureRenameUndoSources(forwardMoves)
			if err != nil {
				warning = err.Error()
				err = nil
				record = nil
			}
		}
		var undoRecords []undoRecord
		if record != nil {
			undoRecords = []undoRecord{*record}
		}
		return fileMutationMsg{Action: action, Cwd: cwd, Err: err, UndoRecords: undoRecords, UndoRecordWarning: warning, StagedFrom: stagedFrom, StagedTo: stagedTo, DropStaged: dropStaged, MovedPaths: movedPaths}
	}
}

func (a *App) createSymlink(targetArg, linkArg string) tea.Cmd {
	if strings.TrimSpace(targetArg) == "" {
		a.state.Message = "Usage: :ln <target> [link-path]"
		return nil
	}
	if linkArg == "" {
		linkArg = filepath.Base(filepath.Clean(targetArg))
	}
	linkPath, err := util.ResolvePath(linkArg, a.state.Cwd)
	if err != nil {
		a.state.Message = "Invalid symlink path: " + err.Error()
		return nil
	}
	target := targetArg
	cwd := a.state.Cwd
	a.undoSequence++
	undoID := a.undoSequence
	a.state.Message = "Creating symbolic link…"
	return func() tea.Msg {
		result := fileMutationMsg{Action: fmt.Sprintf("Created symlink %s → %s", filepath.Base(linkPath), target), Cwd: cwd}
		if err := fs.CreateSymlink(target, linkPath); err != nil {
			result.Err = err
			return result
		}
		info, err := os.Lstat(linkPath)
		if err == nil {
			identity, identityErr := identityForPath(linkPath, info)
			if identityErr == nil && identity.Strong {
				result.UndoRecords = []undoRecord{{
					ID: undoID, Action: "symbolic link", Kind: "copy",
					Moves: []MovedPath{{Source: target, Destination: linkPath}}, Identities: []fileIdentity{identity},
				}}
				return result
			}
		}
		result.UndoRecordWarning = "symlink created, but its file identity could not be recorded"
		return result
	}
}

func (a *App) setAsyncFileConfirmationWithStaging(prompt string, tier models.ConfirmTier, required string, action, pendingMessage string, dropStaged []string, run func() error) {
	a.setConfirmation(prompt, tier, required, func() error {
		a.confirmCmd = a.startFileMutationWithStaging(action, pendingMessage, "", "", dropStaged, run)
		return nil
	})
}

func (a *App) setAsyncTrashConfirmation(prompt string, targets []string, action, pendingMessage string) {
	paths := append([]string(nil), targets...)
	a.setConfirmation(prompt, models.ConfirmTierLow, "", func() error {
		a.confirmCmd = a.startTrashMutation(action, pendingMessage, paths)
		return nil
	})
}

func (a *App) startTrashMutation(action, pendingMessage string, targets []string) tea.Cmd {
	cwd := a.state.Cwd
	type savedState struct {
		staged     []string
		favourites []string
	}
	saved := make([]savedState, len(targets))
	trackUndo := len(targets) <= maxUndoBatchPaths
	ids := make([]uint64, len(targets))
	if trackUndo {
		for i := range targets {
			a.undoSequence++
			ids[i] = a.undoSequence
		}
	}
	for i, target := range targets {
		for path := range a.state.Staged {
			if pathWithinAny(path, []string{target}) {
				saved[i].staged = append(saved[i].staged, path)
			}
		}
		for _, favorite := range a.state.Favourites {
			if pathWithinAny(favorite, []string{target}) {
				saved[i].favourites = append(saved[i].favourites, favorite)
			}
		}
	}
	a.state.Message = pendingMessage
	return func() tea.Msg {
		result := fileMutationMsg{Action: action, Cwd: cwd}
		failures := make([]error, 0)
		warnings := make([]string, 0)
		for i, target := range targets {
			entry, err := fs.DeleteWithResult(target)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			result.DropStaged = append(result.DropStaged, target)
			if !trackUndo {
				continue
			}
			info, err := lstatForUndo(entry.TrashedPath)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("cannot track %s for undo: %v", filepath.Base(target), err))
				continue
			}
			result.UndoRecords = append(result.UndoRecords, undoRecord{
				ID: ids[i], Action: "move to Trash", Kind: "trash", TrashEntry: &entry,
				Sources: []os.FileInfo{info}, RestoreStaged: saved[i].staged, RestoreFavourites: saved[i].favourites,
			})
		}
		if len(failures) > 0 {
			result.Err = errors.Join(failures...)
		}
		result.PartialSuccess = len(result.DropStaged) > 0
		if !trackUndo && len(result.DropStaged) > 0 {
			warnings = append(warnings, fmt.Sprintf("Trash batch exceeded the %d-entry undo limit", maxUndoBatchPaths))
		}
		if len(warnings) > 0 {
			result.UndoRecordWarning = strings.Join(warnings, "; ")
		}
		return result
	}
}

func (a *App) planFileOperation(action, sourceArg, targetArg string, opts FileOpOptions) tea.Cmd {
	cwd := a.state.Cwd
	a.state.PendingFileOpPlans++
	return func() tea.Msg {
		source, err := util.ResolvePathLexical(sourceArg, cwd)
		if err == nil {
			err = util.EnsureNoSymlinkLoop(source)
		}
		target := ""
		if err == nil {
			target, err = util.ResolvePathLexical(targetArg, cwd)
		}
		if err == nil {
			err = util.EnsureNoSymlinkLoop(target)
		}
		if err == nil {
			if info, statErr := os.Stat(target); statErr == nil && info.IsDir() {
				target = filepath.Join(target, filepath.Base(source))
			} else if statErr != nil && !os.IsNotExist(statErr) {
				err = statErr
			}
		}
		return fileOpPlanMsg{Action: action, Cwd: cwd, Source: source, Target: target, Opts: opts, Err: err}
	}
}

func (a *App) startCommandFileOp(action, cwd, source, target string, opts FileOpOptions) tea.Cmd {
	items := []jobItem{{src: source, dst: target}}
	start := func() tea.Cmd {
		if a.extensions != nil {
			return a.extensions.requestBeforeCopy(action, items, opts, map[string]any{"event": "before-copy", "cwd": cwd, "src": source, "dst": target})
		}
		job, cmd := startJobWithTargets(action, items, opts)
		if job == nil || cmd == nil {
			a.state.Message = "Nothing to " + map[string]string{"copy": "copy", "move": "move"}[action]
			return nil
		}
		if action == "move" {
			job.StagedSources = stagedSourcesForJob(a, items)
		}
		captureJobPathState(job, a)
		a.state.Jobs = append(a.state.Jobs, job)
		verb := map[string]string{"copy": "copy", "move": "move"}[action]
		if opts.DryRun {
			a.state.Message = "Started dry-run " + verb
		} else {
			a.state.Message = "Started background " + verb
		}
		return cmd
	}
	return a.confirmOverwrite(action, items, opts, start)
}

// Parse commands like :cp, :mv, :rename, :view, :fzf

func (a *App) runCommand(cmdStr string) (tea.Model, tea.Cmd) {
	trimmed := strings.TrimSpace(cmdStr)
	if expanded, err := expandConfiguredCommand(trimmed, a.commandAliases); err != nil {
		return a, func() tea.Msg { return err }
	} else {
		trimmed = expanded
	}
	if strings.HasPrefix(trimmed, "!") {
		shellCmdLine := strings.TrimSpace(trimmed[1:])
		if shellCmdLine == "" {
			return a, nil
		}
		a.lastFileAction = nil
		a.lastCommand = trimmed
		cwd := a.state.Cwd
		a.shellSequence++
		sequence := a.shellSequence
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		if a.shellCommands == nil {
			a.shellCommands = make(map[uint64]shellCommandTask)
		}
		a.shellCommands[sequence] = shellCommandTask{cancel: cancel, done: done}
		result := make(chan tea.Msg, 1)
		go func() {
			defer close(done)
			c := newShellCommandContext(ctx, shellCmdLine)
			configureCommandCancellation(c)
			c.Dir = cwd
			output, err := runCommandCombinedBounded(c, maxExternalStdout)
			result <- ShellOutputMsg{Sequence: sequence, Command: shellCmdLine, Output: string(output), Err: err}
			close(result)
		}()
		return a, func() tea.Msg {
			return <-result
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
	case "pin":
		if len(parts) != 1 {
			a.state.Message = "Usage: :pin"
			return a, nil
		}
		if indexOfString(a.state.Favourites, a.state.Cwd) < 0 {
			a.state.Favourites = append(a.state.Favourites, a.state.Cwd)
			a.updateFavouritesFilter()
		}
		slot := indexOfString(a.state.Favourites, a.state.Cwd) + 1
		a.state.Message = fmt.Sprintf("Pinned current folder in slot %d", slot)
		if a.configWritable {
			if err := a.saveFavourites(); err != nil {
				a.state.Message = "Could not save favourite: " + err.Error()
			}
		}
		return a, nil
	case "jump":
		if len(parts) == 1 {
			a.state.Mode = models.ModeFavourites
			a.state.FavouritesSearch = false
			a.state.FavouritesQuery = ""
			a.state.FavCursor = 0
			a.updateFavouritesFilter()
			return a, nil
		}
		if len(parts) != 2 || len(parts[1]) != 1 || parts[1][0] < '1' || parts[1][0] > '9' {
			a.state.Message = "Usage: :jump [1-9]"
			return a, nil
		}
		return a, a.jumpToFavourite(int(parts[1][0] - '1'))
	case "lazygit":
		if len(parts) != 1 {
			a.state.Message = "Usage: :lazygit"
			return a, nil
		}
		program, err := exec.LookPath("lazygit")
		if err != nil {
			a.state.Message = "Error: Lazygit is not installed or is not on PATH"
			return a, nil
		}
		process := exec.Command(program)
		process.Dir = a.state.Cwd
		return a, tea.ExecProcess(process, func(err error) tea.Msg { return externalToolDoneMsg{Program: "Lazygit", Err: err} })
	case "shell":
		if len(parts) != 1 {
			a.state.Message = "Usage: :shell"
			return a, nil
		}
		cwd := a.state.Cwd
		a.state.Message = "Opening interactive shell in " + cwd
		shell := newInteractiveShell()
		shell.Dir = cwd
		return a, tea.ExecProcess(shell, func(err error) tea.Msg {
			return interactiveShellDoneMsg{Err: err}
		})

	case "history-clear":
		if len(parts) != 1 {
			a.state.Message = "Usage: :history-clear"
			return a, nil
		}
		a.state.CommandHistory = nil
		a.state.CommandUsageHistory = nil
		a.state.HistoryIndex = 0
		a.commandHistoryDraft = ""
		a.commandHistoryPrefix = ""
		a.persistCommandHistory()
		a.state.Message = "Command history cleared"
		return a, nil

	case "copy-diagnostics":
		if len(parts) != 1 {
			a.state.Message = "Usage: :copy-diagnostics"
			return a, nil
		}
		return a, a.copyToClipboard("terminal diagnostics", terminalDiagnostics(a.state))

	case "reload-config":
		return a.reloadConfigCommand(parts)
	case "profile":
		return a.profileCommand(parts)
	case "theme":
		return a.themeCommand(parts)
	case "config":
		if len(parts) != 1 {
			a.state.Message = "Usage: :config"
			return a, nil
		}
		path, err := luaConfigPathForUI(a.configPath)
		if err != nil {
			a.state.Message = "Cannot locate Lua config: " + err.Error()
			return a, nil
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			a.state.Message = "Lua config not found; run make install-config, then try :config"
			return a, nil
		}
		return a, a.openPathExternally(path)
	case "refresh":
		if len(parts) != 1 {
			a.state.Message = "Usage: :refresh"
			return a, nil
		}
		a.state.Message = "Refreshing folder…"
		return a, a.reloadDir()

	case "trash":
		if len(parts) > 2 {
			a.state.Message = "Usage: :trash [directory]"
			return a, nil
		}
		target := a.state.Cwd
		if len(parts) == 2 {
			var err error
			target, err = util.ResolvePath(parts[1], a.state.Cwd)
			if err != nil {
				a.state.Message = "Invalid Trash volume path: " + err.Error()
				return a, nil
			}
			info, err := os.Stat(target)
			if err != nil {
				a.state.Message = "Cannot inspect Trash volume path: " + err.Error()
				return a, nil
			}
			if !info.IsDir() {
				a.state.Message = "Trash volume path must be a directory"
				return a, nil
			}
		}
		trashDir, err := fs.EnsureTrashForPath(target)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.loadDirectory(trashDir, &directoryNavigation{Target: trashDir, Source: a.captureHistory(), ErrorPrefix: "Cannot open Trash: "})

	case "gs", "git-status":
		a.state.Message = a.gitStatusSummary()
		return a, a.refreshGitPreview()

	case "ga", "git-add":
		return a, a.stageSelectedFile(true)

	case "stage-all":
		if len(parts) != 1 {
			a.state.Message = "Usage: :stage-all"
			return a, nil
		}
		if a.state.Staged == nil {
			a.state.Staged = make(map[string]bool)
		}
		staged := 0
		for _, file := range a.state.Files {
			path := filepath.Join(a.state.Cwd, file.Name)
			if !a.state.Staged[path] {
				a.state.Staged[path] = true
				staged++
			}
		}
		a.state.Message = fmt.Sprintf("Staged %d visible item(s)", staged)
		return a, nil

	case "unstage-all":
		if len(parts) != 1 {
			a.state.Message = "Usage: :unstage-all"
			return a, nil
		}
		unstaged := 0
		for _, file := range a.state.Files {
			path := filepath.Join(a.state.Cwd, file.Name)
			if a.state.Staged[path] {
				delete(a.state.Staged, path)
				unstaged++
			}
		}
		a.state.Message = fmt.Sprintf("Unstaged %d visible item(s)", unstaged)
		return a, nil

	case "ghs", "git-stage-hunk":
		hunkNumber, err := parseGitHunkNumber(parts)
		if err != nil {
			a.state.Message = err.Error()
			return a, nil
		}
		return a, a.stageSelectedHunk(true, hunkNumber)

	case "gu", "git-unstage":
		return a, a.stageSelectedFile(false)

	case "ghu", "git-unstage-hunk":
		hunkNumber, err := parseGitHunkNumber(parts)
		if err != nil {
			a.state.Message = err.Error()
			return a, nil
		}
		return a, a.stageSelectedHunk(false, hunkNumber)

	case "gopen", "git-open":
		return a, a.openSelectedExternally()

	case "gconflicts", "git-conflicts":
		return a, a.enterGitConflictMode()

	case "gfiles", "git-files":
		a.state.Message = "Loading Git changes…"
		return a, listGitChangesCmd(a.state.Cwd)

	case "gbr", "git-branch":
		a.state.Message = "Loading Git branches…"
		return a, listGitBranchesCmd(a.state.Cwd)

	case "gco", "git-switch":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :gco <branch>") }
		}
		return a, a.confirmGitBranchSwitch("Switch to branch "+parts[1]+"?", parts[1], "", false)

	case "gcb", "git-create":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :gcb <branch> [start-point]") }
		}
		startPoint := ""
		if len(parts) > 2 {
			startPoint = parts[2]
		}
		return a, a.confirmGitBranchSwitch("Create branch "+parts[1]+"?", parts[1], startPoint, true)

	case "gd", "git-difftool":
		return a, a.openGitDiffTool()

	case "cd":
		if len(parts) < 2 {
			return a, nil
		}
		if parts[1] == "-" {
			if a.previousDirectory == "" {
				a.state.Message = "No previous directory"
				return a, nil
			}
			return a.changeDirTo(a.previousDirectory)
		}

		target, err := util.ResolvePathLexical(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.loadDirectory(target, &directoryNavigation{Target: target, Source: a.captureHistory(), EnterName: filepath.Base(target), ErrorPrefix: "Cannot open directory: "})

	case "cp":
		opts, operands, err := parseFileOpArgs(parts[1:], fileOpOptionsFromConfig(a.fileOps))
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(operands) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :cp [options] <source> <dest>") }
		}
		return a, a.planFileOperation("copy", operands[0], operands[1], opts)

	case "mv":
		opts, operands, err := parseFileOpArgs(parts[1:], fileOpOptionsFromConfig(a.fileOps))
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(operands) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :mv [options] <source> <dest>") }
		}
		return a, a.planFileOperation("move", operands[0], operands[1], opts)

	case "del":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :del <file>") }
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		a.setAsyncTrashConfirmation(fmt.Sprintf("Move %s to trash?", filepath.Base(target)), []string{target}, "Moved to trash", "Moving to trash…")
		return a, nil

	case "restore":
		if len(parts) > 2 {
			a.state.Message = "Usage: :restore [trashed-path]"
			return a, nil
		}
		target := ""
		if len(parts) == 2 {
			target, err = util.ResolvePath(parts[1], a.state.Cwd)
		} else {
			_, target, _ = a.selectedFilePath()
			if target == "" {
				a.state.Message = "Usage: :restore [trashed-path] (select an item in Trash/files)"
				return a, nil
			}
		}
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		cwd := a.state.Cwd
		return a, func() tea.Msg {
			err := fs.RestoreTrashEntry(target)
			return fileMutationMsg{Action: "Restored to original location", Cwd: cwd, Err: err, ForgetUndoTrashPath: target}
		}

	case "chmod":
		if len(parts) < 2 {
			a.state.Message = "Usage: :chmod <octal-mode> [path...]"
			return a, nil
		}
		value, parseErr := strconv.ParseUint(parts[1], 8, 12)
		if parseErr != nil || value > 0o7777 {
			a.state.Message = "Invalid mode: use an octal permission such as 644, 755, or 4755"
			return a, nil
		}
		mode := os.FileMode(value & 0o777)
		if value&0o4000 != 0 {
			mode |= os.ModeSetuid
		}
		if value&0o2000 != 0 {
			mode |= os.ModeSetgid
		}
		if value&0o1000 != 0 {
			mode |= os.ModeSticky
		}
		var targets []string
		if len(parts) == 2 {
			_, target, ok := a.selectedFilePath()
			if !ok {
				a.state.Message = "Nothing selected"
				return a, nil
			}
			targets = append(targets, target)
		} else if len(parts) == 3 && parts[2] == "--staged" {
			for path, staged := range a.state.Staged {
				if staged {
					targets = append(targets, path)
				}
			}
			if len(targets) == 0 {
				a.state.Message = "No staged paths"
				return a, nil
			}
		} else {
			for _, rawPath := range parts[2:] {
				if rawPath == "--staged" {
					a.state.Message = "Usage: :chmod <octal-mode> [path...] or :chmod <octal-mode> --staged"
					return a, nil
				}
				target, resolveErr := util.ResolvePath(rawPath, a.state.Cwd)
				if resolveErr != nil {
					a.state.Message = "Cannot change permissions: " + resolveErr.Error()
					return a, nil
				}
				targets = append(targets, target)
			}
		}
		uniqueTargets := make([]string, 0, len(targets))
		seenTargets := make(map[string]struct{}, len(targets))
		for _, target := range targets {
			target = filepath.Clean(target)
			if _, exists := seenTargets[target]; exists {
				continue
			}
			seenTargets[target] = struct{}{}
			uniqueTargets = append(uniqueTargets, target)
		}
		if len(uniqueTargets) > maxUndoBatchPaths {
			a.state.Message = fmt.Sprintf("Cannot change permissions on more than %d items at once", maxUndoBatchPaths)
			return a, nil
		}
		sort.Strings(uniqueTargets)
		if len(uniqueTargets) == 0 {
			a.state.Message = "No paths to change"
			return a, nil
		}
		return a, func() tea.Msg {
			changes := make([]permissionChangeResult, 0, len(uniqueTargets))
			for _, target := range uniqueTargets {
				before, err := os.Lstat(target)
				if err != nil {
					changes = append(changes, permissionChangeResult{Path: target, Err: err})
					continue
				}
				identity, err := identityForPath(target, before)
				if err != nil {
					changes = append(changes, permissionChangeResult{Path: target, Err: err})
					continue
				}
				err = fs.Chmod(target, mode)
				changes = append(changes, permissionChangeResult{
					Path: target, PreviousMode: permissionMode(before.Mode()), Identity: identity, Err: err,
				})
			}
			return permissionsChangedMsg{Mode: mode, Changes: changes}
		}

	case "undo":
		if len(parts) != 1 {
			a.state.Message = "Usage: :undo"
			return a, nil
		}
		return a, a.undoLastOperation()

	case "pdel":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :pdel <file>") }
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}

		a.setAsyncFileConfirmationWithStaging(fmt.Sprintf("Permanently delete %s?", filepath.Base(target)), models.ConfirmTierHigh, "DELETE", "Permanently deleted", "Deleting permanently…", []string{target}, func() error {
			return fs.PermanentDelete(target)
		})
		return a, nil

	case "rename":
		if len(parts) < 3 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :rename <old> <new>") }
		}
		oldName := parts[1]
		newName := parts[2]
		cwd := a.state.Cwd
		src := filepath.Join(cwd, oldName)
		return a, a.startFileMutationWithStaging("Renamed", "Renaming…", src, filepath.Join(cwd, newName), nil, func() error {
			return fs.Rename(src, newName)
		})

	case "rename-regex":
		if len(parts) != 3 {
			a.state.Message = "Usage: :rename-regex <pattern> <replacement> (staged files in this directory)"
			return a, nil
		}
		stagedPaths := make([]string, 0, len(a.state.Staged))
		for path, staged := range a.state.Staged {
			if staged && filepath.Clean(filepath.Dir(path)) == filepath.Clean(a.state.Cwd) {
				stagedPaths = append(stagedPaths, path)
			}
		}
		sort.Strings(stagedPaths)
		if len(stagedPaths) == 0 {
			a.state.Message = "Stage files in this directory before batch renaming"
			return a, nil
		}
		plan, err := fs.PlanBatchRename(stagedPaths, parts[1], parts[2])
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		if len(plan) == 0 {
			a.state.Message = "No staged filenames matched the rename pattern"
			return a, nil
		}
		movedPaths := make([]MovedPath, len(plan))
		for i, item := range plan {
			movedPaths[i] = MovedPath{Source: item.Source, Destination: item.Destination}
		}
		prompt := fmt.Sprintf("Rename %d staged item(s)?", len(plan))
		a.setConfirmation(prompt, models.ConfirmTierLow, "", func() error {
			a.confirmCmd = a.startFileMutationWithDetails("Renamed staged files", "Renaming staged files…", "", "", nil, movedPaths, func() error {
				return fs.ApplyBatchRename(plan)
			})
			return nil
		})
		a.state.ConfirmDetails = make([]string, 0, len(plan))
		for _, item := range plan {
			a.state.ConfirmDetails = append(a.state.ConfirmDetails, filepath.Base(item.Source)+" → "+filepath.Base(item.Destination))
		}
		return a, nil

	case "N", "n":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :N <path> [path...]") }
		}
		items, err := expandCreateItems(parts[1:])
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		return a, a.startCreateItemsMutation("Created items", "Creating items…", items)

	case "mkdir":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :mkdir <path> [path...] ") }
		}
		directories := make([]string, len(parts)-1)
		for i, path := range parts[1:] {
			if !strings.HasSuffix(filepath.ToSlash(path), "/") {
				path += string(filepath.Separator)
			}
			directories[i] = path
		}
		return a, a.startCreateItemsMutation("Created directories", "Creating directories…", directories)

	case "touch":
		if len(parts) < 2 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :touch <path> [path...] ") }
		}
		rawPaths := append([]string(nil), parts[1:]...)
		cwd := a.state.Cwd
		return a, a.startTrackedCreateMutation("Created files", "Creating files…", len(rawPaths), "some paths changed", func() ([]string, error) {
			return touchItemsTracked(cwd, rawPaths)
		})

	case "ln", "symlink":
		if len(parts) < 2 || len(parts) > 3 {
			return a, func() tea.Msg { return fmt.Errorf("usage: :ln <target> [link-path]") }
		}
		linkPath := ""
		if len(parts) == 3 {
			linkPath = parts[2]
		}
		return a, a.createSymlink(parts[1], linkPath)

	case "view":
		if len(parts) == 1 {
			a.state.ShowPreview = !a.state.ShowPreview
			return a, tea.Batch(a.startPreviewUpdate(), a.continueMacroPlayback())
		}
		target, err := util.ResolvePath(parts[1], a.state.Cwd)
		if err != nil {
			return a, func() tea.Msg { return err }
		}
		c := newExternalOpenCommand(target)
		return a, tea.ExecProcess(c, func(err error) tea.Msg {
			return err
		})
	case "fzf":
		return a, a.openFolderFzf()
	case "find":
		includeIgnored, project := false, false
		for _, option := range parts[1:] {
			switch option {
			case "--all":
				includeIgnored = true
			case "--project":
				project = true
			default:
				return a, func() tea.Msg { return fmt.Errorf("usage: :find [--project] [--all]") }
			}
		}
		return a, a.openRecursiveFinder(includeIgnored, project)
	case "drives", "mounts":
		return a, a.openMounts()
	case "w", "write":
		if err := a.saveRuntimeConfig(); err != nil {
			a.state.Message = "Could not save runtime config: " + err.Error()
		} else {
			a.state.Message = "Saved runtime config"
		}
		return a, nil
	case "wq", "x":
		if err := a.saveRuntimeConfig(); err != nil {
			a.state.Message = "Could not save runtime config: " + err.Error()
			return a, nil
		}
		return a, a.requestQuit()
	case "q", "quit", "q!":
		return a, a.requestQuit()
	case "h", "help":
		a.showKeyHelp = !a.showKeyHelp
		return a, nil
	case "preview", "vs", "sp":
		a.state.ShowPreview = !a.state.ShowPreview
		return a, tea.Batch(a.startPreviewUpdate(), a.continueMacroPlayback())
	case "e", "edit":
		if len(parts) > 1 {
			target, err := util.ResolvePath(parts[1], a.state.Cwd)
			if err != nil {
				return a, func() tea.Msg { return err }
			}
			return a, a.openPathExternally(target)
		}
		return a, a.openSelectedExternally()
	case "open-with":
		if len(parts) < 2 {
			a.state.Message = "Usage: :open-with <program> [args...]"
			return a, nil
		}
		_, path, ok := a.selectedFilePath()
		if !ok {
			a.state.Message = "Nothing selected"
			return a, nil
		}
		command, err := directFileOpenCommand(parts[1:], path)
		if err != nil {
			a.state.Message = "Cannot open with command: " + err.Error()
			return a, nil
		}
		command.Stdout = os.Stdout
		command.Stderr = os.Stderr
		program := parts[1]
		return a, tea.ExecProcess(command, func(err error) tea.Msg {
			return externalOpenDoneMsg{Program: program, Err: err}
		})
	case "set":
		const usage = "Usage: :set hidden|nohidden|icons|noicons|sizes|nosizes|previewtext|nopreviewtext|sort=name|size|time|ext"
		if len(parts) != 2 {
			a.state.Message = usage
			return a, nil
		}
		opt := parts[1]
		var cmd tea.Cmd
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
		case "sizes":
			a.state.ShowSizes = true
		case "nosizes":
			a.state.ShowSizes = false
		case "previewtext":
			a.state.ShowPreviewText = true
			cmd = a.startPreviewUpdate()
		case "nopreviewtext":
			a.state.ShowPreviewText = false
			cmd = a.startPreviewUpdate()
		default:
			if strings.HasPrefix(opt, "sort=") {
				sortMode := strings.TrimPrefix(opt, "sort=")
				switch sortMode {
				case "name", "size", "time", "ext":
					a.state.SortMode = sortMode
					a.applySearch()
				default:
					a.state.Message = usage
				}
			} else {
				a.state.Message = "Unknown option: " + safeTerminalText(opt)
			}
		}
		return a, tea.Batch(cmd, a.continueMacroPlayback())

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
			return a, a.continueMacroPlayback()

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
			return a, a.continueMacroPlayback()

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

func expandConfiguredCommand(input string, aliases map[string]string) (string, error) {
	return expandConfiguredCommandDepth(input, aliases, make(map[string]bool), 0)
}

func expandConfiguredCommandDepth(input string, aliases map[string]string, visited map[string]bool, depth int) (string, error) {
	if len(aliases) == 0 || strings.HasPrefix(input, "!") {
		return input, nil
	}
	if depth >= 16 {
		return "", fmt.Errorf("command alias expansion exceeded 16 levels")
	}
	parts, err := parseCommandArgs(input)
	if err != nil || len(parts) == 0 {
		return input, err
	}
	name := strings.TrimPrefix(parts[0], ":")
	command, found := aliases[name]
	if !found {
		return input, nil
	}
	if visited[name] {
		return "", fmt.Errorf("command alias cycle includes %q", name)
	}
	command = strings.TrimSpace(command)
	if strings.HasPrefix(command, "!") {
		if len(parts) > 1 {
			return "", fmt.Errorf("shell command alias %q does not accept arguments", name)
		}
		return command, nil
	}
	commandParts, err := parseCommandArgs(command)
	if err != nil {
		return "", fmt.Errorf("invalid command alias %q: %w", name, err)
	}
	if len(commandParts) == 0 {
		return "", fmt.Errorf("command alias %q has no command", name)
	}
	commandParts = append(commandParts, parts[1:]...)
	encoded := make([]string, len(commandParts))
	for index, part := range commandParts {
		encoded[index] = escapeCommandToken(part)
	}
	visited[name] = true
	expanded, err := expandConfiguredCommandDepth(strings.Join(encoded, " "), aliases, visited, depth+1)
	delete(visited, name)
	return expanded, err
}

func escapeCommandToken(value string) string {
	if value == "" {
		return `""`
	}
	var encoded strings.Builder
	for _, char := range value {
		if unicode.IsSpace(char) || char == '\\' || char == '\'' || char == '"' {
			encoded.WriteRune('\\')
		}
		encoded.WriteRune(char)
	}
	return encoded.String()
}

func runCommandCombinedBounded(cmd *exec.Cmd, limit int) ([]byte, error) {
	output := &cappedBuffer{limit: max(0, limit)}
	cmd.Stdout = output
	cmd.Stderr = output
	err := cmd.Run()
	if output.exceeded {
		return output.buffer.Bytes(), errExternalOutputLimit
	}
	return output.buffer.Bytes(), err
}

func parseGitHunkNumber(parts []string) (int, error) {
	if len(parts) == 1 {
		return 1, nil
	}
	if len(parts) != 2 {
		return 0, fmt.Errorf("usage: :%s [hunk-number]", parts[0])
	}
	number, err := strconv.Atoi(parts[1])
	if err != nil || number < 1 {
		return 0, fmt.Errorf("hunk number must be a positive integer")
	}
	return number, nil
}

func parseFileOpArgs(args []string, base FileOpOptions) (FileOpOptions, []string, error) {
	opts := base
	operands := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			operands = append(operands, args[i+1:]...)
			break
		}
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
			if err := fs.ValidateConflictPolicy(opts.ConflictPolicy); err != nil {
				return opts, nil, err
			}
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
			if err != nil || workers <= 0 || workers > maxFileOpWorkers {
				return opts, nil, fmt.Errorf("worker count must be between 1 and %d: %s", maxFileOpWorkers, value)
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
			if strings.HasPrefix(arg, "-") {
				return opts, nil, fmt.Errorf("unknown file operation option: %s", arg)
			}
			operands = append(operands, arg)
		}
	}
	if err := fs.ValidateConflictPolicy(opts.ConflictPolicy); err != nil {
		return opts, nil, err
	}
	return opts, operands, nil
}

func parseCommandArgs(input string) ([]string, error) {
	if input == "" {
		return nil, nil
	}

	var args []string
	var current strings.Builder
	var quote rune
	escaping := false
	tokenStarted := false

	flush := func() {
		if tokenStarted {
			args = append(args, current.String())
			current.Reset()
			tokenStarted = false
		}
	}

	for _, r := range input {
		if escaping {
			current.WriteRune(r)
			tokenStarted = true
			escaping = false
			continue
		}

		if quote == 0 {
			switch r {
			case '\\':
				tokenStarted = true
				escaping = true
			case '\'', '"':
				tokenStarted = true
				quote = r
			case ' ', '\t', '\n':
				flush()
			default:
				current.WriteRune(r)
				tokenStarted = true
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
			tokenStarted = true
			escaping = true
			continue
		}
		current.WriteRune(r)
		tokenStarted = true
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
	case "ln", "symlink":
		if len(parts) <= 3 {
			return parts
		}
		return []string{parts[0], parts[1], strings.Join(parts[2:], " ")}
	case "cd", "del", "view":
		return []string{parts[0], strings.Join(parts[1:], " ")}
	case "pdel":
		if parts[1] == "--confirm" || strings.HasPrefix(parts[1], "--confirm=") {
			return append(parts[:2], strings.Join(parts[2:], " "))
		}
		return []string{parts[0], strings.Join(parts[1:], " ")}
	case "cp", "mv":
		return normalizeFileOpCommandArgs(parts)
	case "rename":
		return []string{parts[0], strings.Join(parts[1:len(parts)-1], " "), parts[len(parts)-1]}
	default:
		return parts
	}
}

func normalizeFileOpCommandArgs(parts []string) []string {
	if len(parts) <= 2 {
		return parts
	}
	options := make([]string, 0, len(parts)-1)
	operands := make([]string, 0, len(parts)-1)
	endOptions := false
	for i := 1; i < len(parts); i++ {
		arg := parts[i]
		if !endOptions && arg == "--" {
			options = append(options, arg)
			endOptions = true
			continue
		}
		if endOptions || !strings.HasPrefix(arg, "-") || arg == "-" {
			operands = append(operands, arg)
			continue
		}
		options = append(options, arg)
		if !strings.Contains(arg, "=") && (arg == "--conflict" || arg == "--buffer" || arg == "--workers" || arg == "--retry") && i+1 < len(parts) {
			i++
			options = append(options, parts[i])
		}
	}
	if len(operands) < 2 {
		return append(append([]string{parts[0]}, options...), operands...)
	}
	args := append([]string{parts[0]}, options...)
	args = append(args, strings.Join(operands[:len(operands)-1], " "), operands[len(operands)-1])
	return args
}

// createItemsTracked returns the smallest set of paths created by the batch.
// When a parent directory was created for an item, it represents its new
// descendants too, so undo can move the tree to Trash once without racing
// against itself or recording duplicate paths.
func createItemsTracked(cwd string, items []string) ([]string, error) {
	created := make(map[string]bool)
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
			return collapseCreatedPaths(created), fmt.Errorf("invalid path: %s", raw)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(cwd, target)
		}
		target = filepath.Clean(target)
		if err := util.EnsureNoSymlinkLoop(filepath.Dir(target)); err != nil {
			return collapseCreatedPaths(created), err
		}
		missingDirs, targetWasMissing, err := missingCreatePaths(target)
		if err != nil {
			return collapseCreatedPaths(created), err
		}
		if !targetWasMissing && !isDir {
			return collapseCreatedPaths(created), fmt.Errorf("create file %q: %w", target, os.ErrExist)
		}
		if !targetWasMissing && isDir {
			info, statErr := os.Lstat(target)
			if statErr != nil {
				return collapseCreatedPaths(created), fmt.Errorf("inspect directory target %q: %w", target, statErr)
			}
			if !info.IsDir() {
				return collapseCreatedPaths(created), fmt.Errorf("create directory %q: target exists and is not a directory", target)
			}
			continue
		}
		if isDir {
			missingDirs = append(missingDirs, target)
		}
		// Create each missing directory exclusively. MkdirAll would report
		// success if another process won a race to create the path, making an
		// unrelated directory look like an OFiles-owned undo target.
		sort.Slice(missingDirs, func(i, j int) bool { return len(missingDirs[i]) < len(missingDirs[j]) })
		for _, dir := range missingDirs {
			if err := os.Mkdir(dir, 0755); err != nil {
				return collapseCreatedPaths(created), fmt.Errorf("create directory %q: %w", dir, err)
			}
			created[dir] = true
			fs.InvalidateDirCache(filepath.Dir(dir))
		}
		if targetWasMissing {
			if !isDir {
				if err := fs.CreateFile(target); err != nil {
					return collapseCreatedPaths(created), err
				}
				created[target] = true
			}
		}
	}
	return collapseCreatedPaths(created), nil
}

// missingCreatePaths reports directories and the final item that did not
// exist before creation. Stat errors other than absence fail closed so undo
// never claims ownership of a path it could not inspect.
func missingCreatePaths(target string) ([]string, bool, error) {
	_, err := os.Lstat(target)
	targetMissing := errors.Is(err, os.ErrNotExist)
	if err != nil && !targetMissing {
		return nil, false, fmt.Errorf("inspect create target %q: %w", target, err)
	}
	if !targetMissing {
		return nil, false, nil
	}
	parent := filepath.Dir(target)
	var missing []string
	for {
		info, statErr := os.Lstat(parent)
		if statErr == nil {
			if !info.IsDir() {
				return nil, false, fmt.Errorf("parent %q is not a directory", parent)
			}
			break
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			return nil, false, fmt.Errorf("inspect create parent %q: %w", parent, statErr)
		}
		missing = append(missing, parent)
		next := filepath.Dir(parent)
		if next == parent {
			return nil, false, fmt.Errorf("no existing parent for %q", target)
		}
		parent = next
	}
	return missing, true, nil
}

func collapseCreatedPaths(paths map[string]bool) []string {
	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) < len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})
	roots := make([]string, 0, len(ordered))
	for _, path := range ordered {
		if !pathWithinAny(path, roots) {
			roots = append(roots, path)
		}
	}
	return roots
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
	if len(cleaned) > maxCreateItems {
		return nil, fmt.Errorf("create command expands to more than %d items", maxCreateItems)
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
	return expandBraceStringDepth(input, 0)
}

func expandBraceStringDepth(input string, depth int) ([]string, error) {
	if depth > maxCreateBraceDepth {
		return nil, fmt.Errorf("create command exceeds the maximum brace expansion depth of %d", maxCreateBraceDepth)
	}
	open := findUnescaped(input, '{')
	if open == -1 {
		return []string{input}, nil
	}
	close := findMatchingBrace(input, open)
	if close == -1 {
		return nil, fmt.Errorf("invalid group: missing '}'")
	}

	prefix := input[:open]
	// Command arguments are joined with spaces so a brace group can contain
	// whitespace-separated choices. When a directory prefix is its own token
	// (`base/ {one,two}`), that token separator is not part of the path.
	trimmedPrefix := strings.TrimRightFunc(prefix, unicode.IsSpace)
	separatorPrefix := strings.HasSuffix(trimmedPrefix, "/") || strings.HasSuffix(trimmedPrefix, "\\")
	if len(trimmedPrefix) < len(prefix) && separatorPrefix {
		prefix = trimmedPrefix
	}
	group := input[open+1 : close]
	suffix := input[close+1:]

	options, err := splitGroupOptions(group)
	if err != nil {
		return nil, err
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("invalid group: empty group")
	}

	post, err := expandBraceStringDepth(suffix, depth+1)
	if err != nil {
		return nil, err
	}

	results := make([]string, 0)
	for _, opt := range options {
		opt = strings.TrimSpace(opt)
		if opt == "" {
			continue
		}
		expandedOpt, err := expandBraceStringDepth(opt, depth+1)
		if err != nil {
			return nil, err
		}
		for _, e := range expandedOpt {
			for _, s := range post {
				if len(results) >= maxCreateItems {
					return nil, fmt.Errorf("create command expands to more than %d items", maxCreateItems)
				}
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

type directoryLoadedMsg struct {
	Cwd        string
	Sequence   uint64
	Files      []models.FileInfo
	Err        error
	Navigation *directoryNavigation
}

type directoryNavigation struct {
	Target        string
	Source        HistoryItem
	Select        string
	Restore       *HistoryItem
	HistoryAction string
	EnterName     string
	ShowHidden    bool
	Cursor        *int
	NormalMode    bool
	ErrorPrefix   string
}

func (a *App) loadDirectory(target string, nav *directoryNavigation) tea.Cmd {
	a.state.LoadingDirectory = true
	a.pendingNavigation = true
	a.reloadSequence++
	sequence := a.reloadSequence
	cwd := a.state.Cwd
	return func() tea.Msg {
		files, err := fs.ListDir(target)
		return directoryLoadedMsg{Cwd: cwd, Sequence: sequence, Files: files, Err: err, Navigation: nav}
	}
}

func (a *App) loadFavourite(target string) tea.Cmd {
	a.state.LoadingDirectory = true
	a.pendingNavigation = true
	a.reloadSequence++
	sequence := a.reloadSequence
	cwd := a.state.Cwd
	nav := &directoryNavigation{
		Target:      target,
		Source:      a.captureHistory(),
		NormalMode:  true,
		ErrorPrefix: "Favourite unavailable: ",
	}
	return func() tea.Msg {
		info, err := os.Stat(target)
		if err != nil {
			return directoryLoadedMsg{Cwd: cwd, Sequence: sequence, Err: err, Navigation: nav}
		}
		if !info.IsDir() {
			nav.Target = filepath.Dir(target)
			nav.Select = filepath.Base(target)
		}
		files, err := fs.ListDir(nav.Target)
		return directoryLoadedMsg{Cwd: cwd, Sequence: sequence, Files: files, Err: err, Navigation: nav}
	}
}

func (a *App) reloadDir() tea.Cmd {
	cwd := a.state.Cwd
	if a.pendingNavigation {
		// A refresh of the old view must not invalidate an in-flight move to a
		// different directory. The destination load will refresh the visible list.
		fs.InvalidateDirCache(cwd)
		return nil
	}
	a.reloadSequence++
	sequence := a.reloadSequence
	return func() tea.Msg {
		fs.InvalidateDirCache(cwd)
		files, err := fs.ListDir(cwd)
		return directoryLoadedMsg{Cwd: cwd, Sequence: sequence, Files: files, Err: err}
	}
}

type commandCompletionMsg struct {
	Original  string
	Completed string
	Cwd       string
	Feedback  string
}

func (a *App) autocompleteCommand() tea.Cmd {
	original := a.state.Command
	cwd := a.state.Cwd
	configPath := a.configPath
	aliases := cloneStringMap(a.commandAliases)
	return func() tea.Msg {
		completed := autocompleteCommandTextWithAliases(original, cwd, aliases)
		if profileNames, err := config.LuaProfileNames(configPath); err == nil {
			if profileCompletion := autocompleteLuaProfileArgument(original, profileNames); profileCompletion != "" {
				completed = profileCompletion
			}
		}
		if themeNames, err := config.LuaThemeNames(configPath); err == nil {
			if themeCompletion := autocompleteLuaThemeArgument(original, themeNames); themeCompletion != "" {
				completed = themeCompletion
			}
		}
		return commandCompletionMsg{
			Original:  original,
			Completed: completed,
			Cwd:       cwd,
			Feedback:  commandCompletionFeedback(original, completed, aliases),
		}
	}
}

func autocompleteLuaProfileArgument(command string, names []string) string {
	return autocompleteLuaModuleArgument(command, ":profile ", names)
}

func autocompleteLuaThemeArgument(command string, names []string) string {
	return autocompleteLuaModuleArgument(command, ":theme ", names)
}

func autocompleteLuaModuleArgument(command, prefix string, names []string) string {
	if !strings.HasPrefix(command, prefix) {
		return ""
	}
	argument := strings.TrimPrefix(command, prefix)
	if strings.HasSuffix(argument, " ") {
		candidate := strings.TrimSuffix(argument, " ")
		for _, name := range names {
			if name == candidate {
				return command
			}
		}
	}
	if strings.ContainsAny(argument, " \t\n") {
		return ""
	}
	matches := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasPrefix(name, argument) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	if len(matches) == 1 {
		return prefix + matches[0] + " "
	}
	if len(matches) < 2 {
		return ""
	}
	common := matches[0]
	for _, match := range matches[1:] {
		limit := min(len(common), len(match))
		index := 0
		for index < limit && common[index] == match[index] {
			index++
		}
		common = common[:index]
	}
	if len(common) <= len(argument) {
		return command
	}
	return prefix + common
}

func commandCompletionFeedback(original, completed string, aliases map[string]string) string {
	if completed != original || !strings.HasPrefix(original, ":") || strings.HasPrefix(original, ":!") {
		return ""
	}
	partial := strings.TrimPrefix(original, ":")
	if partial == "" || strings.ContainsAny(partial, " \t\n") {
		return ""
	}

	seen := make(map[string]struct{}, len(CommandRegistry)+len(aliases))
	for name, metadata := range CommandRegistry {
		if name != "" && strings.HasPrefix(name, partial) {
			seen[name] = struct{}{}
		}
		for _, alias := range metadata.Aliases {
			if alias != "" && strings.HasPrefix(alias, partial) {
				seen[alias] = struct{}{}
			}
		}
	}
	for name := range aliases {
		if name != "" && strings.HasPrefix(name, partial) {
			seen[name] = struct{}{}
		}
	}
	matches := make([]string, 0, len(seen))
	for name := range seen {
		matches = append(matches, name)
	}
	sort.Strings(matches)
	if len(matches) == 0 {
		return "No command matches " + partial
	}
	if len(matches) == 1 {
		return "Command: " + matches[0]
	}
	const maxFeedbackMatches = 5
	message := "Commands: " + strings.Join(matches[:min(len(matches), maxFeedbackMatches)], ", ")
	if len(matches) > maxFeedbackMatches {
		message += fmt.Sprintf(" (+%d)", len(matches)-maxFeedbackMatches)
	}
	return message
}

func autocompleteCommandTextWithAliases(cmdStr, cwd string, aliases map[string]string) string {
	if completed, ok := completeCommandName(cmdStr, aliases); ok {
		return completed
	}
	return autocompleteCommandText(cmdStr, cwd)
}

func completeCommandName(cmdStr string, aliases map[string]string) (string, bool) {
	if !strings.HasPrefix(cmdStr, ":") || strings.HasPrefix(cmdStr, ":!") {
		return "", false
	}
	input := strings.TrimPrefix(cmdStr, ":")
	if strings.ContainsAny(input, " \t\n") {
		return "", false
	}

	partial := input
	seen := make(map[string]struct{}, len(CommandRegistry)+len(aliases))
	for name, metadata := range CommandRegistry {
		if name != "" {
			seen[name] = struct{}{}
		}
		for _, alias := range metadata.Aliases {
			if alias != "" {
				seen[alias] = struct{}{}
			}
		}
	}
	for name := range aliases {
		if name != "" {
			seen[name] = struct{}{}
		}
	}
	if _, exactMatch := seen[partial]; partial != "" && exactMatch {
		return ":" + partial + " ", true
	}

	matches := make([]string, 0, len(seen))
	for name := range seen {
		if strings.HasPrefix(name, partial) {
			matches = append(matches, name)
		}
	}
	sort.Strings(matches)
	if len(matches) == 1 {
		return ":" + matches[0] + " ", true
	}
	if len(matches) == 0 {
		return "", false
	}

	common := matches[0]
	for _, match := range matches[1:] {
		limit := len(common)
		if len(match) < limit {
			limit = len(match)
		}
		index := 0
		for index < limit && common[index] == match[index] {
			index++
		}
		common = common[:index]
	}
	if len(common) > len(partial) {
		return ":" + common, true
	}
	return cmdStr, true
}

func autocompleteCommandText(cmdStr, cwd string) string {
	isShell := strings.HasPrefix(cmdStr, ":!")
	if !strings.HasPrefix(cmdStr, ":") {
		return cmdStr
	}

	prefixLen := 1
	if isShell {
		prefixLen = 2
	}

	input := cmdStr[prefixLen:]
	hasTrailingSpace := len(strings.TrimRightFunc(input, unicode.IsSpace)) < len(input)

	// If empty or just space, nothing to do
	if strings.TrimSpace(input) == "" {
		return cmdStr
	}

	words := scanCompletionWords(input)
	if isShell && shellCompletionOS() == "windows" {
		words = scanWindowsShellCompletionWords(input)
	}
	if len(words) == 0 {
		return cmdStr
	}
	hasTrailingSpace = words[len(words)-1].end < len(input)
	parts := make([]string, len(words))
	for i := range words {
		parts[i] = words[i].value
	}

	cmd := parts[0]
	if cmd == "rename-regex" && len(parts) > 1 {
		return cmdStr
	}

	if !isShell {
		switch cmd {
		case "cd", "trash", "cp", "mv", "del", "pdel", "rename", "rename-regex", "drives", "mounts", "N", "n", "gco", "gcb", "git-switch", "git-create", "set", "ln", "symlink", "open-with":
			// OK
		default:
			return cmdStr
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
			partial = words[len(words)-1].value
		}
	}

	if isShell && completingCommand {
		if match, completion := completeFromPath(partial); match != "" {
			cmdStr = cmdStr[:prefixLen] + completion
			if match == partial {
				cmdStr += " "
			}
		}
		return cmdStr
	}
	if !isShell && cmd == "open-with" {
		completingProgram := len(words) == 1 && hasTrailingSpace || len(words) == 2 && !hasTrailingSpace
		if completingProgram {
			programPrefix := ""
			if !hasTrailingSpace {
				programPrefix = words[1].value
			}
			if programPrefix == "" {
				return cmdStr
			}
			if match, completion := completeFromPath(programPrefix); match != "" {
				start := prefixLen + words[1].start
				if hasTrailingSpace {
					start = len(cmdStr)
				}
				cmdStr = cmdStr[:start] + completion
				if match == programPrefix {
					cmdStr += " "
				}
			}
			return cmdStr
		}
	}

	if !isShell && completingCommand {
		return cmdStr + " "
	}
	if !isShell && cmd == "set" {
		return autocompleteSetOption(cmdStr, prefixLen, words, partial, hasTrailingSpace)
	}
	if !isShell && (cmd == "gco" || cmd == "gcb" || cmd == "git-switch" || cmd == "git-create") {
		return completeGitBranchArgument(cmdStr, cwd, parts, hasTrailingSpace)
	}
	if !isShell && cmd == "rename" {
		argumentIndex := len(words) - 1
		if hasTrailingSpace {
			argumentIndex = len(words)
		}
		if argumentIndex >= 2 {
			return cmdStr
		}
	}

	// Resolve dir and base
	dir := cwd
	base := ""
	separators := string(filepath.Separator)
	if runtime.GOOS == "windows" {
		separators = `/\`
	}

	// Handle ~
	expandedPartial := partial
	if strings.HasPrefix(partial, "~") {
		home, _ := os.UserHomeDir()
		if partial == "~" {
			expandedPartial = home
		} else if strings.HasPrefix(partial, "~/") || strings.HasPrefix(partial, "~"+string(filepath.Separator)) {
			expandedPartial = filepath.Join(home, partial[2:])
		}
	}

	if expandedPartial != "" {
		if os.IsPathSeparator(partial[len(partial)-1]) {
			if filepath.IsAbs(expandedPartial) {
				dir = expandedPartial
			} else {
				dir = filepath.Join(cwd, expandedPartial)
			}
			base = ""
		} else {
			if partial == "~" {
				start := prefixLen + words[len(words)-1].start
				if isShell {
					token, ok := shellPathCompletionToken(expandedPartial+string(filepath.Separator), shellCompletionOS())
					if !ok {
						return cmdStr
					}
					return cmdStr[:start] + token
				}
				return cmdStr[:start] + escapeCommandArg("~"+string(filepath.Separator))
			}
			if filepath.IsAbs(expandedPartial) {
				dir = filepath.Dir(expandedPartial)
			} else {
				dir = filepath.Join(cwd, filepath.Dir(expandedPartial))
			}
			base = filepath.Base(expandedPartial)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return cmdStr
	}

	var matches []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, base) && (strings.HasPrefix(base, ".") || !strings.HasPrefix(name, ".")) {
			if (cmd == "cd" || cmd == "trash") && !e.IsDir() {
				continue
			}
			matches = append(matches, name)
		}
	}

	if len(matches) == 0 {
		return cmdStr
	}

	// Pick first match
	matchName := matches[0]

	// Construct new arg
	var newArg string

	dirPart := ""
	lastSep := strings.LastIndexAny(partial, separators)
	if lastSep != -1 {
		dirPart = partial[:lastSep+1]
	}
	newArg = dirPart + matchName

	// Add slash if dir
	fullPath := filepath.Join(dir, matchName)
	info, err := os.Stat(fullPath)
	if err == nil && info.IsDir() {
		separator := string(filepath.Separator)
		if lastSep != -1 {
			separator = partial[lastSep : lastSep+1]
		}
		newArg += separator
	}
	if isShell {
		if strings.HasPrefix(partial, "~") {
			newArg = fullPath
			if info != nil && info.IsDir() {
				newArg += string(filepath.Separator)
			}
		}
		token, safe := shellPathCompletionToken(newArg, shellCompletionOS())
		if !safe {
			return cmdStr
		}
		newArg = token
	} else {
		newArg = escapeCommandArg(newArg)
	}

	// Replace in command
	if hasTrailingSpace {
		cmdStr += newArg
	} else {
		cmdStr = cmdStr[:prefixLen+words[len(words)-1].start]
		cmdStr += newArg
	}
	return cmdStr
}

func autocompleteSetOption(cmdStr string, prefixLen int, words []completionWord, partial string, hasTrailingSpace bool) string {
	if len(words) > 2 {
		return cmdStr
	}
	options := []string{"hidden", "nohidden", "icons", "noicons", "sizes", "nosizes", "previewtext", "nopreviewtext", "sort=name", "sort=size", "sort=time", "sort=ext"}
	for _, option := range options {
		if !strings.HasPrefix(option, partial) {
			continue
		}
		if hasTrailingSpace {
			return cmdStr + option + " "
		}
		start := prefixLen + words[len(words)-1].start
		return cmdStr[:start] + option + " "
	}
	return cmdStr
}

type completionWord struct {
	value string
	end   int
	start int
}

// scanCompletionWords accepts unfinished quotes because completion runs while
// the user is still typing an argument.
func scanCompletionWords(input string) []completionWord {
	var words []completionWord
	var current strings.Builder
	var quote rune
	started, escaping := false, false
	start := 0
	for byteOffset, character := range input {
		if !started && !unicode.IsSpace(character) {
			start = byteOffset
			started = true
		}
		if escaping {
			current.WriteRune(character)
			escaping = false
			continue
		}
		if character == '\\' && quote != '\'' {
			escaping = true
			continue
		}
		if quote != 0 {
			if character == quote {
				quote = 0
			} else {
				current.WriteRune(character)
			}
			continue
		}
		if character == '\'' || character == '"' {
			quote = character
			continue
		}
		if unicode.IsSpace(character) {
			if started {
				words = append(words, completionWord{value: current.String(), start: start, end: byteOffset})
				current.Reset()
				started = false
			}
			continue
		}
		current.WriteRune(character)
	}
	if escaping {
		current.WriteRune('\\')
	}
	if started {
		words = append(words, completionWord{value: current.String(), start: start, end: len(input)})
	}
	return words
}

func completeGitBranchArgument(cmdStr, cwd string, parts []string, hasTrailingSpace bool) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	branches, err := fs.ListGitBranchesContext(ctx, cwd)
	if err != nil || len(branches) == 0 {
		return cmdStr
	}
	partial := ""
	if !hasTrailingSpace && len(parts) > 1 {
		partial = parts[len(parts)-1]
	}
	for _, branch := range branches {
		if !strings.HasPrefix(branch, partial) {
			continue
		}
		completion := escapeCommandArg(branch)
		if hasTrailingSpace || len(parts) > 1 {
			separator := strings.LastIndex(cmdStr, " ") + 1
			return cmdStr[:separator] + completion + " "
		}
		return cmdStr
	}
	return cmdStr
}

func escapeCommandArg(value string) string {
	if value == "" {
		return value
	}
	return escapeCommandToken(value)
}

func completeFromPath(prefix string) (string, string) {
	path := os.Getenv("PATH")
	dirs := filepath.SplitList(path)

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, prefix) {
				// Check if executable
				// Follow symlinks just as process lookup does: a symlink to an
				// executable is valid, while one to a non-executable file is not.
				info, err := os.Stat(filepath.Join(dir, name))
				if err == nil && executableForCompletion(info.Mode(), name, runtime.GOOS, os.Getenv("PATHEXT")) {
					completion, safe := shellCompletionToken(name, runtime.GOOS)
					if !safe {
						continue
					}
					// PATH lookup gives earlier directories precedence. Entries
					// from os.ReadDir are sorted, matching the old first-result
					// behavior without scanning the rest of PATH.
					return name, completion
				}
			}
		}
	}
	return "", ""
}

func shellCompletionToken(name, goos string) (string, bool) {
	if name == "" || !utf8.ValidString(name) {
		return "", false
	}
	for _, char := range name {
		if unicode.IsControl(char) {
			return "", false
		}
	}
	if goos == "windows" {
		for _, char := range name {
			safe := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
				char >= '0' && char <= '9' || strings.ContainsRune("._+-", char)
			if !safe {
				return "", false
			}
		}
		return name, true
	}
	if isPlainShellToken(name) {
		return name, true
	}
	return "'" + strings.ReplaceAll(name, "'", "'\\''") + "'", true
}

func isPlainShellToken(name string) bool {
	for _, char := range name {
		safe := char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' ||
			char >= '0' && char <= '9' || strings.ContainsRune("._+-", char)
		if !safe {
			return false
		}
	}
	return true
}

func executableForCompletion(mode os.FileMode, name, goos, pathExt string) bool {
	if mode.IsDir() {
		return false
	}
	if goos != "windows" {
		return mode&0111 != 0
	}
	extension := strings.ToLower(filepath.Ext(name))
	if extension == "" {
		return false
	}
	if strings.TrimSpace(pathExt) == "" {
		pathExt = ".COM;.EXE;.BAT;.CMD"
	}
	for _, candidate := range strings.Split(pathExt, ";") {
		candidate = strings.ToLower(strings.TrimSpace(candidate))
		if candidate != "" && candidate[0] != '.' {
			candidate = "." + candidate
		}
		if extension == candidate {
			return true
		}
	}
	return false
}
