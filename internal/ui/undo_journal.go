package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

const (
	undoJournalVersion = 1
	maxUndoJournalSize = 2 << 20
)

type undoJournal struct {
	Version int                 `json:"version"`
	Records []undoJournalRecord `json:"records"`
}

type undoJournalRecord struct {
	ID                uint64           `json:"id"`
	Action            string           `json:"action"`
	Kind              string           `json:"kind"`
	Path              string           `json:"path,omitempty"`
	PreviousMode      uint32           `json:"previous_mode,omitempty"`
	AppliedMode       uint32           `json:"applied_mode,omitempty"`
	Moves             []MovedPath      `json:"moves,omitempty"`
	Identities        []fileIdentity   `json:"identities"`
	TrashEntry        *fs.TrashEntry   `json:"trash_entry,omitempty"`
	BackupIdentity    fileIdentity     `json:"backup_identity,omitempty"`
	TrashEntries      []*fs.TrashEntry `json:"trash_entries,omitempty"`
	BackupIdentities  []fileIdentity   `json:"backup_identities,omitempty"`
	RestoreStaged     []string         `json:"restore_staged,omitempty"`
	RestoreFavourites []string         `json:"restore_favourites,omitempty"`
}

func loadUndoJournal(path string) ([]undoRecord, uint64, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, fmt.Errorf("inspect undo journal: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errors.New("undo journal is not a regular file")
	}
	if info.Size() > maxUndoJournalSize {
		return nil, 0, fmt.Errorf("undo journal exceeds %d KiB", maxUndoJournalSize/1024)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, fmt.Errorf("read undo journal: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var journal undoJournal
	if err := decoder.Decode(&journal); err != nil {
		return nil, 0, fmt.Errorf("decode undo journal: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, 0, errors.New("undo journal contains trailing data")
	}
	if journal.Version != undoJournalVersion {
		return nil, 0, fmt.Errorf("unsupported undo journal version %d", journal.Version)
	}
	if len(journal.Records) > maxUndoHistory {
		return nil, 0, fmt.Errorf("undo journal contains more than %d records", maxUndoHistory)
	}
	records := make([]undoRecord, 0, len(journal.Records))
	var sequence uint64
	for _, saved := range journal.Records {
		if !validJournalRecord(saved) {
			return nil, 0, fmt.Errorf("undo journal contains invalid %q record %d", saved.Kind, saved.ID)
		}
		if saved.ID > sequence {
			sequence = saved.ID
		}
		records = append(records, undoRecord{
			ID: saved.ID, Action: saved.Action, Kind: saved.Kind,
			Path: saved.Path, PreviousMode: os.FileMode(saved.PreviousMode), AppliedMode: os.FileMode(saved.AppliedMode),
			Moves: append([]MovedPath(nil), saved.Moves...), Identities: append([]fileIdentity(nil), saved.Identities...),
			TrashEntry: saved.TrashEntry, BackupIdentity: saved.BackupIdentity,
			TrashEntries: cloneTrashEntries(saved.TrashEntries), BackupIdentities: append([]fileIdentity(nil), saved.BackupIdentities...),
			RestoreStaged: saved.RestoreStaged, RestoreFavourites: saved.RestoreFavourites,
		})
	}
	return records, sequence, nil
}

func acquireUndoJournalLease(path string) (*os.File, error) {
	return acquirePersistentFileLease(path, "undo journal")
}

func acquirePersistentFileLease(path, description string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create %s directory: %w", description, err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open %s lock: %w", description, err)
	}
	locked, err := tryCheckpointFileLock(lock)
	if err != nil {
		_ = lock.Close()
		return nil, fmt.Errorf("lock %s: %w", description, err)
	}
	if !locked {
		_ = lock.Close()
		return nil, fmt.Errorf("%s is already in use by another OFiles instance", description)
	}
	return lock, nil
}

func validJournalRecord(record undoJournalRecord) bool {
	if record.ID == 0 || strings.TrimSpace(record.Action) == "" {
		return false
	}
	switch record.Kind {
	case "rename", "move", "copy", "overwrite-move", "overwrite-copy", "overwrite-copy-batch":
		if len(record.Moves) == 0 || len(record.Moves) != len(record.Identities) {
			return false
		}
		if (record.Kind == "move" || record.Kind == "overwrite-copy") && len(record.Moves) != 1 {
			return false
		}
		for index, move := range record.Moves {
			if move.Source == "" || move.Destination == "" || !record.Identities[index].Strong {
				return false
			}
		}
		if record.Kind == "overwrite-move" || record.Kind == "overwrite-copy" {
			return len(record.Moves) == 1 && record.TrashEntry != nil &&
				record.TrashEntry.TrashedPath != "" &&
				filepath.Clean(record.TrashEntry.OriginalPath) == filepath.Clean(record.Moves[0].Destination) &&
				record.BackupIdentity.Strong
		}
		if record.Kind == "overwrite-copy-batch" {
			if len(record.TrashEntries) != len(record.Moves) || len(record.BackupIdentities) != len(record.Moves) {
				return false
			}
			for index, backup := range record.TrashEntries {
				if backup == nil || backup.TrashedPath == "" ||
					filepath.Clean(backup.OriginalPath) != filepath.Clean(record.Moves[index].Destination) ||
					!record.BackupIdentities[index].Strong {
					return false
				}
			}
		}
	case "trash":
		return record.TrashEntry != nil && record.TrashEntry.OriginalPath != "" && record.TrashEntry.TrashedPath != "" && len(record.Identities) == 1 && record.Identities[0].Strong
	case "chmod":
		return filepath.IsAbs(record.Path) && len(record.Identities) == 1 && record.Identities[0].Strong &&
			validPermissionMode(os.FileMode(record.PreviousMode)) && validPermissionMode(os.FileMode(record.AppliedMode))
	default:
		return false
	}
	return true
}

func journalRecord(record undoRecord) (undoJournalRecord, bool) {
	identities := append([]fileIdentity(nil), record.Identities...)
	paths := make([]string, 0)
	switch record.Kind {
	case "rename", "move", "copy", "overwrite-move", "overwrite-copy", "overwrite-copy-batch":
		if len(record.Moves) == 0 {
			return undoJournalRecord{}, false
		}
		for _, move := range record.Moves {
			paths = append(paths, move.Destination)
		}
	case "trash":
		if record.TrashEntry == nil {
			return undoJournalRecord{}, false
		}
		paths = append(paths, record.TrashEntry.TrashedPath)
	case "chmod":
		if !filepath.IsAbs(record.Path) {
			return undoJournalRecord{}, false
		}
		paths = append(paths, record.Path)
	default:
		return undoJournalRecord{}, false
	}
	if len(identities) == 0 {
		if len(record.Sources) != len(paths) {
			return undoJournalRecord{}, false
		}
		identities = make([]fileIdentity, len(paths))
		for index, path := range paths {
			identity, err := identityForPath(path, record.Sources[index])
			if err != nil || !identity.Strong {
				return undoJournalRecord{}, false
			}
			identities[index] = identity
		}
	}
	backupIdentity := record.BackupIdentity
	if (record.Kind == "overwrite-move" || record.Kind == "overwrite-copy") && !backupIdentity.Strong && record.TrashEntry != nil {
		backupInfo := record.BackupSource
		if backupInfo == nil {
			backupInfo, _ = os.Lstat(record.TrashEntry.TrashedPath)
		}
		if backupInfo != nil {
			backupIdentity, _ = identityForPath(record.TrashEntry.TrashedPath, backupInfo)
		}
	}
	backupIdentities := append([]fileIdentity(nil), record.BackupIdentities...)
	if record.Kind == "overwrite-copy-batch" {
		if len(backupIdentities) != len(record.Moves) || len(record.TrashEntries) != len(record.Moves) {
			return undoJournalRecord{}, false
		}
		for index, entry := range record.TrashEntries {
			if entry == nil {
				return undoJournalRecord{}, false
			}
			if !backupIdentities[index].Strong {
				var backupInfo os.FileInfo
				if len(record.BackupSources) == len(record.Moves) {
					backupInfo = record.BackupSources[index]
				}
				if backupInfo == nil {
					backupInfo, _ = os.Lstat(entry.TrashedPath)
				}
				if backupInfo == nil {
					return undoJournalRecord{}, false
				}
				backupIdentities[index], _ = identityForPath(entry.TrashedPath, backupInfo)
			}
		}
	}
	result := undoJournalRecord{
		ID: record.ID, Action: record.Action, Kind: record.Kind,
		Path: record.Path, PreviousMode: uint32(record.PreviousMode), AppliedMode: uint32(record.AppliedMode),
		Moves: append([]MovedPath(nil), record.Moves...), Identities: identities,
		TrashEntry: record.TrashEntry, BackupIdentity: backupIdentity,
		TrashEntries: cloneTrashEntries(record.TrashEntries), BackupIdentities: backupIdentities,
		RestoreStaged:     append([]string(nil), record.RestoreStaged...),
		RestoreFavourites: append([]string(nil), record.RestoreFavourites...),
	}
	return result, validJournalRecord(result)
}

func (a *App) persistUndoHistory() {
	if a.undoJournalPath == "" || a.undoJournalLock == nil {
		return
	}
	journal := undoJournal{Version: undoJournalVersion, Records: make([]undoJournalRecord, 0, len(a.undoHistory))}
	for _, record := range a.undoHistory {
		if saved, ok := journalRecord(record); ok {
			journal.Records = append(journal.Records, saved)
		}
	}
	if len(journal.Records) == 0 {
		if err := os.Remove(a.undoJournalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			a.addUndoJournalWarning(err)
		}
		return
	}
	data, err := json.Marshal(journal)
	if err != nil {
		a.addUndoJournalWarning(err)
		return
	}
	if len(data) > maxUndoJournalSize {
		a.addUndoJournalWarning(fmt.Errorf("journal exceeds %d KiB", maxUndoJournalSize/1024))
		return
	}
	if err := atomicWriteUndoJournal(a.undoJournalPath, data); err != nil {
		a.addUndoJournalWarning(err)
	}
}

func (a *App) addUndoJournalWarning(err error) {
	warning := "undo journal not saved: " + err.Error()
	if !strings.Contains(a.state.Message, warning) {
		a.state.Message = strings.TrimSpace(a.state.Message + " · " + warning)
	}
}

func atomicWriteUndoJournal(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create journal directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".undo-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary journal: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return fmt.Errorf("secure temporary journal: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return fmt.Errorf("write journal: %w", err)
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return fmt.Errorf("sync journal: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close journal: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace journal: %w", err)
	}
	return nil
}
