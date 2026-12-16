package ui

import (
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/fs"
)

const maxUndoHistory = 50
const maxUndoBatchPaths = 10000

type undoRecord struct {
	ID                uint64
	Action            string
	Kind              string
	Path              string
	PreviousMode      os.FileMode
	AppliedMode       os.FileMode
	Moves             []MovedPath
	Sources           []os.FileInfo
	Identities        []fileIdentity
	TrashEntry        *fs.TrashEntry
	BackupSource      os.FileInfo
	BackupIdentity    fileIdentity
	TrashEntries      []*fs.TrashEntry
	BackupSources     []os.FileInfo
	BackupIdentities  []fileIdentity
	RestoreStaged     []string
	RestoreFavourites []string
}

func (a *App) appendUndo(record undoRecord) {
	record = cloneUndoRecord(record)
	a.undoHistory = append(a.undoHistory, record)
	if record.ID > a.undoSequence {
		a.undoSequence = record.ID
	}
	if overflow := len(a.undoHistory) - maxUndoHistory; overflow > 0 {
		a.undoHistory = append([]undoRecord(nil), a.undoHistory[overflow:]...)
	}
	a.persistUndoHistory()
}

func cloneUndoRecord(record undoRecord) undoRecord {
	record.Moves = append([]MovedPath(nil), record.Moves...)
	record.Sources = append([]os.FileInfo(nil), record.Sources...)
	record.Identities = append([]fileIdentity(nil), record.Identities...)
	record.BackupSources = append([]os.FileInfo(nil), record.BackupSources...)
	record.BackupIdentities = append([]fileIdentity(nil), record.BackupIdentities...)
	record.TrashEntries = cloneTrashEntries(record.TrashEntries)
	record.RestoreStaged = append([]string(nil), record.RestoreStaged...)
	record.RestoreFavourites = append([]string(nil), record.RestoreFavourites...)
	if record.TrashEntry != nil {
		entry := *record.TrashEntry
		record.TrashEntry = &entry
	}
	return record
}

func (a *App) replaceUndoRecord(record undoRecord) {
	for index := range a.undoHistory {
		if a.undoHistory[index].ID == record.ID {
			a.undoHistory[index] = cloneUndoRecord(record)
			a.persistUndoHistory()
			return
		}
	}
}

func (a *App) removeUndo(id uint64) {
	for i, record := range a.undoHistory {
		if record.ID == id {
			a.undoHistory = append(a.undoHistory[:i], a.undoHistory[i+1:]...)
			a.persistUndoHistory()
			return
		}
	}
}

func (a *App) forgetRestoredTrashPath(path string) {
	clean := filepath.Clean(path)
	changed := false
	for i := 0; i < len(a.undoHistory); {
		record := a.undoHistory[i]
		if record.Kind == "overwrite-copy-batch" {
			matched := -1
			for index, entry := range record.TrashEntries {
				if entry != nil && filepath.Clean(entry.TrashedPath) == clean {
					matched = index
					break
				}
			}
			if matched >= 0 {
				record.Moves = removeMovedPathAt(record.Moves, matched)
				if len(record.Sources) > matched {
					record.Sources = append(record.Sources[:matched], record.Sources[matched+1:]...)
				}
				if len(record.Identities) > matched {
					record.Identities = append(record.Identities[:matched], record.Identities[matched+1:]...)
				}
				record.TrashEntries = append(record.TrashEntries[:matched], record.TrashEntries[matched+1:]...)
				if len(record.BackupSources) > matched {
					record.BackupSources = append(record.BackupSources[:matched], record.BackupSources[matched+1:]...)
				}
				if len(record.BackupIdentities) > matched {
					record.BackupIdentities = append(record.BackupIdentities[:matched], record.BackupIdentities[matched+1:]...)
				}
				if len(record.Moves) == 0 {
					a.undoHistory = append(a.undoHistory[:i], a.undoHistory[i+1:]...)
				} else {
					a.undoHistory[i] = cloneUndoRecord(record)
					i++
				}
				changed = true
				continue
			}
		}
		matched := (record.Kind == "trash" || record.Kind == "overwrite-move" || record.Kind == "overwrite-copy") && record.TrashEntry != nil && filepath.Clean(record.TrashEntry.TrashedPath) == clean
		if matched {
			a.undoHistory = append(a.undoHistory[:i], a.undoHistory[i+1:]...)
			changed = true
			continue
		}
		i++
	}
	if changed {
		a.persistUndoHistory()
	}
}

func removeMovedPathAt(paths []MovedPath, index int) []MovedPath {
	if index < 0 || index >= len(paths) {
		return paths
	}
	return append(paths[:index], paths[index+1:]...)
}

func (a *App) undoLastOperation() tea.Cmd {
	if a.undoPendingID != 0 {
		a.state.Message = "An undo is already running"
		return nil
	}
	if len(a.undoHistory) == 0 {
		a.state.Message = "Nothing to undo"
		return nil
	}
	record := a.undoHistory[len(a.undoHistory)-1]
	a.undoPendingID = record.ID
	a.state.Message = "Undoing " + record.Action + "…"
	cwd := a.state.Cwd
	return func() tea.Msg {
		var moves []MovedPath
		var err error
		action := "Undid " + record.Action
		var dropStaged []string
		switch record.Kind {
		case "chmod":
			err = undoChmodRecord(record)
		case "trash":
			moves, err = undoTrashRecord(record)
		case "rename":
			moves, err = undoRenameRecord(record)
		case "move":
			moves, err = undoMovedOperation(record)
		case "overwrite-move":
			moves, err = undoOverwrittenMoveOperation(record)
		case "overwrite-copy":
			err = undoOverwrittenCopyOperation(record)
			action = "Undid overwritten copy; moved replacement to Trash"
			if len(record.Moves) == 1 {
				dropStaged = []string{record.Moves[0].Destination}
			}
		case "overwrite-copy-batch":
			remaining, completed, undoErr := undoOverwrittenCopyBatch(record)
			err = undoErr
			unit := "files"
			if completed == 1 {
				unit = "file"
			}
			action = fmt.Sprintf("Undid %d replaced %s; moved replacements to Trash", completed, unit)
			if undoErr != nil && completed > 0 {
				recordCopy := remaining
				return fileMutationMsg{
					Action: action, Cwd: cwd, Err: undoErr, UndoRecordID: record.ID,
					UndoRecordReplacement: &recordCopy,
				}
			}
			for _, move := range record.Moves {
				dropStaged = append(dropStaged, move.Destination)
			}
		case "copy":
			err = undoCopiedOperation(record)
			description := record.Action
			if description == "" {
				description = "copy"
			}
			action = "Undid " + description + " to Trash"
			for _, move := range record.Moves {
				dropStaged = append(dropStaged, move.Destination)
			}
		default:
			err = fmt.Errorf("cannot undo unsupported operation %q", record.Kind)
		}
		return fileMutationMsg{
			Action: action, Cwd: cwd, Err: err, UndoRecordID: record.ID, DropStaged: dropStaged,
			MovedPaths: moves, RestoreStaged: record.RestoreStaged, RestoreFavourites: record.RestoreFavourites,
		}
	}
}

func cloneTrashEntries(entries []*fs.TrashEntry) []*fs.TrashEntry {
	if entries == nil {
		return nil
	}
	cloned := make([]*fs.TrashEntry, len(entries))
	for index, entry := range entries {
		if entry != nil {
			copy := *entry
			cloned[index] = &copy
		}
	}
	return cloned
}

func undoOverwrittenCopyBatch(record undoRecord) (undoRecord, int, error) {
	count := len(record.Moves)
	if count == 0 || (len(record.Sources) != count && len(record.Identities) != count) || len(record.TrashEntries) != count || (len(record.BackupSources) != count && len(record.BackupIdentities) != count) {
		return record, 0, fmt.Errorf("directory merge undo history entry is incomplete")
	}
	for index := range record.Moves {
		if record.TrashEntries[index] == nil {
			return record, 0, fmt.Errorf("directory merge undo is missing the saved destination for %q", record.Moves[index].Destination)
		}
		one := undoRecord{
			Kind: "overwrite-copy", Moves: []MovedPath{record.Moves[index]}, TrashEntry: record.TrashEntries[index],
		}
		if len(record.Sources) == count {
			one.Sources = []os.FileInfo{record.Sources[index]}
		}
		if len(record.Identities) == count {
			one.Identities = []fileIdentity{record.Identities[index]}
		}
		if len(record.BackupSources) == count {
			one.BackupSource = record.BackupSources[index]
		}
		if len(record.BackupIdentities) == count {
			one.BackupIdentity = record.BackupIdentities[index]
		}
		if err := undoOverwrittenCopyOperation(one); err != nil {
			if index == 0 {
				return record, 0, err
			}
			return sliceMergedUndoRecord(record, index), index, err
		}
	}
	return undoRecord{}, count, nil
}

func sliceMergedUndoRecord(record undoRecord, start int) undoRecord {
	remaining := record
	remaining.Moves = append([]MovedPath(nil), record.Moves[start:]...)
	if len(record.Sources) == len(record.Moves) {
		remaining.Sources = append([]os.FileInfo(nil), record.Sources[start:]...)
	}
	if len(record.Identities) == len(record.Moves) {
		remaining.Identities = append([]fileIdentity(nil), record.Identities[start:]...)
	}
	remaining.TrashEntries = cloneTrashEntries(record.TrashEntries[start:])
	if len(record.BackupSources) == len(record.Moves) {
		remaining.BackupSources = append([]os.FileInfo(nil), record.BackupSources[start:]...)
	}
	if len(record.BackupIdentities) == len(record.Moves) {
		remaining.BackupIdentities = append([]fileIdentity(nil), record.BackupIdentities[start:]...)
	}
	return remaining
}

func undoOverwrittenCopyOperation(record undoRecord) error {
	if len(record.Moves) != 1 || (len(record.Sources) != 1 && len(record.Identities) != 1) || record.TrashEntry == nil {
		return fmt.Errorf("overwritten copy history entry is incomplete")
	}
	move := record.Moves[0]
	backup := record.TrashEntry
	if filepath.Clean(backup.OriginalPath) != filepath.Clean(move.Destination) {
		return fmt.Errorf("overwritten copy backup does not match destination %q", move.Destination)
	}
	current, err := os.Lstat(move.Destination)
	if err != nil {
		return fmt.Errorf("cannot undo overwritten copy: inspect %q: %w", move.Destination, err)
	}
	if !undoSourceMatches(record, 0, move.Destination, current) {
		return fmt.Errorf("cannot undo overwritten copy: %q now refers to a different file", move.Destination)
	}
	backupInfo, err := os.Lstat(backup.TrashedPath)
	if err != nil {
		return fmt.Errorf("cannot undo overwritten copy: inspect saved destination %q: %w", backup.TrashedPath, err)
	}
	if record.BackupSource != nil {
		if !os.SameFile(record.BackupSource, backupInfo) {
			return fmt.Errorf("cannot undo overwritten copy: saved destination %q now refers to a different file", backup.TrashedPath)
		}
	} else if !record.BackupIdentity.Strong {
		return fmt.Errorf("cannot undo overwritten copy: saved destination identity is unavailable")
	} else if identity, identityErr := identityForPath(backup.TrashedPath, backupInfo); identityErr != nil || !record.BackupIdentity.matches(identity) {
		return fmt.Errorf("cannot undo overwritten copy: saved destination %q now refers to a different file", backup.TrashedPath)
	}
	output, err := fs.TrashWithResult(move.Destination)
	if err != nil {
		return fmt.Errorf("undo overwritten copy: move replacement to Trash: %w", err)
	}
	if err := fs.RestoreTrashEntry(backup.TrashedPath); err != nil {
		if restored, statErr := os.Lstat(move.Destination); statErr == nil {
			matchesBackup := false
			if record.BackupSource != nil {
				matchesBackup = os.SameFile(record.BackupSource, restored)
			} else if identity, identityErr := identityForPath(move.Destination, restored); identityErr == nil {
				matchesBackup = record.BackupIdentity.matches(identity)
			}
			if matchesBackup {
				return nil
			}
		}
		if rollbackErr := fs.RestoreTrashEntry(output.TrashedPath); rollbackErr != nil {
			return fmt.Errorf("saved destination could not be restored (%v), and replacement rollback failed: %w", err, rollbackErr)
		}
		return fmt.Errorf("restore saved destination: %w", err)
	}
	return nil
}

func undoCopiedOperation(record undoRecord) error {
	if len(record.Moves) == 0 || (len(record.Sources) != len(record.Moves) && len(record.Identities) != len(record.Moves)) {
		return fmt.Errorf("copy history entry is incomplete")
	}
	for index, move := range record.Moves {
		current, err := os.Lstat(move.Destination)
		if err != nil {
			return fmt.Errorf("cannot undo copy: inspect %q: %w", move.Destination, err)
		}
		if !undoSourceMatches(record, index, move.Destination, current) {
			return fmt.Errorf("cannot undo copy: %q now refers to a different file", move.Destination)
		}
	}
	var trashed []fs.TrashEntry
	for _, move := range record.Moves {
		entry, err := fs.TrashWithResult(move.Destination)
		if err == nil {
			trashed = append(trashed, entry)
			continue
		}
		for index := len(trashed) - 1; index >= 0; index-- {
			if rollbackErr := fs.RestoreTrashEntry(trashed[index].TrashedPath); rollbackErr != nil {
				return fmt.Errorf("undo copy stopped at %q (%v); rollback of %q failed: %w", move.Destination, err, trashed[index].OriginalPath, rollbackErr)
			}
		}
		return fmt.Errorf("undo copy: move %q to Trash: %w", move.Destination, err)
	}
	return nil
}

func captureRenameUndoSources(moves []MovedPath) ([]os.FileInfo, error) {
	sources := make([]os.FileInfo, len(moves))
	for i, move := range moves {
		info, err := lstatForUndo(move.Destination)
		if err != nil {
			return nil, fmt.Errorf("inspect renamed path %q for undo: %w", move.Destination, err)
		}
		sources[i] = info
	}
	return sources, nil
}

func undoRenameRecord(record undoRecord) ([]MovedPath, error) {
	if len(record.Moves) == 0 || (len(record.Sources) != len(record.Moves) && len(record.Identities) != len(record.Moves)) {
		return nil, fmt.Errorf("rename history entry is incomplete")
	}
	plan := make([]fs.RenamePlan, len(record.Moves))
	reverse := make([]MovedPath, len(record.Moves))
	for i, move := range record.Moves {
		current, err := os.Lstat(move.Destination)
		if err != nil {
			return nil, fmt.Errorf("cannot undo rename: inspect %q: %w", move.Destination, err)
		}
		if !undoSourceMatches(record, i, move.Destination, current) {
			return nil, fmt.Errorf("cannot undo rename: %q now refers to a different file", move.Destination)
		}
		plan[i] = fs.RenamePlan{Source: move.Destination, Destination: move.Source}
		reverse[i] = MovedPath{Source: move.Destination, Destination: move.Source}
	}
	if err := fs.ApplyBatchRename(plan); err != nil {
		return nil, fmt.Errorf("undo rename: %w", err)
	}
	for _, move := range reverse {
		fs.InvalidateDirCache(filepath.Dir(move.Source))
	}
	return reverse, nil
}

func undoTrashRecord(record undoRecord) ([]MovedPath, error) {
	if record.TrashEntry == nil || (len(record.Sources) != 1 && len(record.Identities) != 1) {
		return nil, fmt.Errorf("trash history entry is incomplete")
	}
	entry := record.TrashEntry
	current, err := os.Lstat(entry.TrashedPath)
	if err != nil {
		return nil, fmt.Errorf("cannot undo trash: inspect %q: %w", entry.TrashedPath, err)
	}
	if !undoSourceMatches(record, 0, entry.TrashedPath, current) {
		return nil, fmt.Errorf("cannot undo trash: %q now refers to a different file", entry.TrashedPath)
	}
	if err := fs.RestoreTrashEntry(entry.TrashedPath); err != nil {
		return nil, fmt.Errorf("undo trash: %w", err)
	}
	return []MovedPath{{Source: entry.TrashedPath, Destination: entry.OriginalPath}}, nil
}

func undoMovedOperation(record undoRecord) ([]MovedPath, error) {
	if len(record.Moves) != 1 || (len(record.Sources) != 1 && len(record.Identities) != 1) {
		return nil, fmt.Errorf("cross-device move history entry is incomplete")
	}
	move := record.Moves[0]
	current, err := os.Lstat(move.Destination)
	if err != nil {
		return nil, fmt.Errorf("cannot undo move: inspect %q: %w", move.Destination, err)
	}
	if !undoSourceMatches(record, 0, move.Destination, current) {
		return nil, fmt.Errorf("cannot undo move: %q now refers to a different file", move.Destination)
	}
	options := fs.DefaultCopyOptions()
	options.ConflictPolicy = fs.ConflictSkip
	outcome, err := fs.MoveWithOptions(move.Destination, move.Source, options)
	if err != nil {
		return nil, fmt.Errorf("undo move: %w", err)
	}
	if outcome.Skipped || outcome.DryRun || outcome.Overwritten {
		return nil, fmt.Errorf("cannot undo move: original path %q is unavailable", move.Source)
	}
	return []MovedPath{{Source: move.Destination, Destination: move.Source}}, nil
}

func undoOverwrittenMoveOperation(record undoRecord) ([]MovedPath, error) {
	if len(record.Moves) != 1 || (len(record.Sources) != 1 && len(record.Identities) != 1) || record.TrashEntry == nil {
		return nil, fmt.Errorf("overwritten move history entry is incomplete")
	}
	move := record.Moves[0]
	backup := record.TrashEntry
	if filepath.Clean(backup.OriginalPath) != filepath.Clean(move.Destination) {
		return nil, fmt.Errorf("overwritten move backup does not match destination %q", move.Destination)
	}
	current, err := os.Lstat(move.Destination)
	if err != nil {
		return nil, fmt.Errorf("cannot undo overwritten move: inspect %q: %w", move.Destination, err)
	}
	if !undoSourceMatches(record, 0, move.Destination, current) {
		return nil, fmt.Errorf("cannot undo overwritten move: %q now refers to a different file", move.Destination)
	}
	backupInfo, err := os.Lstat(backup.TrashedPath)
	if err != nil {
		return nil, fmt.Errorf("cannot undo overwritten move: inspect saved destination %q: %w", backup.TrashedPath, err)
	}
	if record.BackupSource != nil {
		if !os.SameFile(record.BackupSource, backupInfo) {
			return nil, fmt.Errorf("cannot undo overwritten move: saved destination %q now refers to a different file", backup.TrashedPath)
		}
	} else if !record.BackupIdentity.Strong {
		return nil, fmt.Errorf("cannot undo overwritten move: saved destination identity is unavailable")
	} else if identity, identityErr := identityForPath(backup.TrashedPath, backupInfo); identityErr != nil || !record.BackupIdentity.matches(identity) {
		return nil, fmt.Errorf("cannot undo overwritten move: saved destination %q now refers to a different file", backup.TrashedPath)
	}
	if _, err := os.Lstat(move.Source); err == nil {
		return nil, fmt.Errorf("cannot undo overwritten move: original path %q is unavailable", move.Source)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("cannot undo overwritten move: inspect original path %q: %w", move.Source, err)
	}

	options := fs.DefaultCopyOptions()
	options.ConflictPolicy = fs.ConflictSkip
	outcome, err := fs.MoveWithOptions(move.Destination, move.Source, options)
	if err != nil {
		return nil, fmt.Errorf("undo overwritten move: restore moved file to source: %w", err)
	}
	if outcome.Skipped || outcome.DryRun || outcome.Overwritten {
		return nil, fmt.Errorf("cannot undo overwritten move: original path %q is unavailable", move.Source)
	}
	if err := fs.RestoreTrashEntry(backup.TrashedPath); err != nil {
		if restored, statErr := os.Lstat(move.Destination); statErr == nil {
			matchesBackup := false
			if record.BackupSource != nil {
				matchesBackup = os.SameFile(record.BackupSource, restored)
			} else if record.BackupIdentity.Strong {
				if identity, identityErr := identityForPath(move.Destination, restored); identityErr == nil {
					matchesBackup = record.BackupIdentity.matches(identity)
				}
			}
			if matchesBackup {
				return []MovedPath{{Source: move.Destination, Destination: move.Source}}, nil
			}
		}
		rollback, rollbackErr := fs.MoveWithOptions(move.Source, move.Destination, options)
		if rollbackErr != nil || rollback.Skipped || rollback.DryRun || rollback.Overwritten {
			return nil, fmt.Errorf("moved file is at %q but saved destination could not be restored (%v); rollback to %q failed (error=%v, skipped=%t)", move.Source, err, move.Destination, rollbackErr, rollback.Skipped)
		}
		return nil, fmt.Errorf("restore saved destination: %w", err)
	}
	return []MovedPath{{Source: move.Destination, Destination: move.Source}}, nil
}

func undoSourceMatches(record undoRecord, index int, path string, current os.FileInfo) bool {
	if index < len(record.Sources) && record.Sources[index] != nil {
		return os.SameFile(record.Sources[index], current)
	}
	if index >= len(record.Identities) || !record.Identities[index].Strong {
		return false
	}
	identity, err := identityForPath(path, current)
	return err == nil && record.Identities[index].matches(identity)
}
