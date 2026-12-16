package ui

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	cryptosubtle "crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

// FileOpOptions configures copy/move job behaviour.
type FileOpOptions struct {
	Context        context.Context
	FromPaste      bool
	ConflictPolicy fs.ConflictPolicy
	DryRun         bool
	BufferSize     int
	Workers        int
	RetryLimit     int
	Resume         bool
}

const maxFileOpWorkers = 64

type overwriteCheckMsg struct {
	Sequence uint64
	Action   string
	Existing []string
	States   map[string]os.FileInfo
	Items    []jobItem
	Opts     FileOpOptions
	Err      error
	Start    func() tea.Cmd
}

type overwriteRecheckMsg struct {
	Sequence uint64
	Action   string
	Items    []jobItem
	Opts     FileOpOptions
	Changed  bool
	Err      error
	Start    func() tea.Cmd
}

type pastePlanMsg struct {
	Sequence uint64
	Action   string
	Cwd      string
	Items    []jobItem
	Renamed  int
	Opts     FileOpOptions
	Err      error
}

type fileOpPlanMsg struct {
	Action string
	Cwd    string
	Source string
	Target string
	Opts   FileOpOptions
	Err    error
}

type fileMutationMsg struct {
	Action                string
	Cwd                   string
	Err                   error
	UndoRecords           []undoRecord
	UndoRecordWarning     string
	UndoRecordID          uint64
	UndoRecordReplacement *undoRecord
	PartialSuccess        bool
	PartialSuccessMessage string
	ForgetUndoTrashPath   string
	RestoreStaged         []string
	RestoreFavourites     []string
	RestoreRenameInput    string
	StagedFrom            string
	StagedTo              string
	DropStaged            []string
	MovedPaths            []MovedPath
}

func (a *App) restoreRetryItems(jobID string, items []jobItem) {
	if a.retryJobs == nil {
		a.retryJobs = make(map[string][]jobItem)
	}
	a.retryJobs[jobID] = append([]jobItem(nil), items...)
	for _, job := range a.state.Jobs {
		if job.ID == jobID {
			job.Retryable = len(items)
			break
		}
	}
}

func (a *App) clearFinishedJobs() int {
	selectedID := ""
	selectedIndex := len(a.state.Jobs) - 1 - a.state.JobCursor
	if selectedIndex >= 0 && selectedIndex < len(a.state.Jobs) && a.state.Jobs[selectedIndex] != nil {
		selectedID = a.state.Jobs[selectedIndex].ID
	}
	kept := a.state.Jobs[:0]
	removed := 0
	for _, job := range a.state.Jobs {
		if job == nil {
			continue
		}
		finished := job.Status == models.JobStatusCompleted || job.Status == models.JobStatusFailed || job.Status == models.JobStatusCanceled
		hasRetries := job.Retryable > 0 || len(a.retryJobs[job.ID]) > 0
		if finished && !hasRetries {
			delete(a.retryJobs, job.ID)
			removed++
			continue
		}
		kept = append(kept, job)
	}
	a.state.Jobs = kept
	selected := false
	for i, job := range kept {
		if job.ID == selectedID {
			a.state.JobCursor = len(kept) - 1 - i
			selected = true
			break
		}
	}
	if !selected && a.state.JobCursor >= len(kept) {
		a.state.JobCursor = len(kept) - 1
	}
	if a.state.JobCursor < 0 {
		a.state.JobCursor = 0
	}
	if removed == 0 {
		a.state.Message = "No finished jobs to clear"
	} else {
		a.state.Message = fmt.Sprintf("Cleared %d finished job(s)", removed)
	}
	return removed
}

func (a *App) retrySelectedJob() tea.Cmd {
	index := len(a.state.Jobs) - 1 - a.state.JobCursor
	if index < 0 || index >= len(a.state.Jobs) {
		a.state.Message = "No job selected"
		return nil
	}
	previous := a.state.Jobs[index]
	items := append([]jobItem(nil), a.retryJobs[previous.ID]...)
	if len(items) == 0 {
		a.state.Message = "No unfinished items to retry"
		return nil
	}
	options := FileOpOptions{
		ConflictPolicy: fs.ConflictPolicy(previous.ConflictPolicy),
		DryRun:         previous.DryRun,
		BufferSize:     previous.BufferSize,
		Workers:        previous.Workers,
		RetryLimit:     previous.RetryLimit,
		Resume:         previous.Resume,
		FromPaste:      previous.FromPaste,
	}
	a.state.ShowJobQueue = false
	cwd := a.state.Cwd
	start := func() tea.Cmd {
		delete(a.retryJobs, previous.ID)
		previous.Retryable = 0
		if a.extensions != nil {
			payload := map[string]any{"event": "before-copy", "cwd": cwd, "action": previous.Action, "item_count": len(items), "retry_of": previous.ID}
			return a.extensions.requestBeforeCopy(previous.Action, items, options, payload)
		}
		job, cmd := startJobWithTargets(previous.Action, items, options)
		if job == nil || cmd == nil {
			a.restoreRetryItems(previous.ID, items)
			a.state.Message = "Cannot retry job"
			return nil
		}
		if options.FromPaste || previous.Action == "move" {
			job.StagedSources = stagedSourcesForJob(a, items)
		}
		captureJobPathState(job, a)
		a.state.Jobs = append(a.state.Jobs, job)
		a.state.Message = fmt.Sprintf("Retrying %d unfinished item(s)", len(items))
		return cmd
	}
	return a.confirmOverwrite(previous.Action, items, options, start)
}

func defaultFileOpOptions() FileOpOptions {
	return FileOpOptions{
		ConflictPolicy: fs.ConflictOverwrite,
		BufferSize:     256 * 1024,
		Workers:        2,
		RetryLimit:     2,
	}
}

func stagedSourcesForJob(a *App, items []jobItem) []string {
	if a == nil {
		return nil
	}
	var staged []string
	for _, item := range items {
		if a.state.Staged[item.src] {
			staged = append(staged, item.src)
		}
	}
	return staged
}

func captureJobPathState(job *models.Job, app *App) {
	if job == nil || app == nil {
		return
	}
	job.OriginalFavourites = append([]string(nil), app.state.Favourites...)
	job.OriginalStagedPaths = job.OriginalStagedPaths[:0]
	for path, selected := range app.state.Staged {
		if selected {
			job.OriginalStagedPaths = append(job.OriginalStagedPaths, path)
		}
	}
	sort.Strings(job.OriginalStagedPaths)
}

func stagedPathsForMoves(staged []string, moves []MovedPath) []string {
	var restored []string
	for _, move := range moves {
		for _, path := range staged {
			if path == move.Source {
				restored = append(restored, path)
				break
			}
		}
	}
	return restored
}

func fileOpOptionsFromConfig(cfg config.FileOpsConfig) FileOpOptions {
	opts := defaultFileOpOptions()
	if cfg.ConflictPolicy != "" {
		opts.ConflictPolicy = fs.ConflictPolicy(cfg.ConflictPolicy)
	}
	if cfg.DryRun {
		opts.DryRun = true
	}
	if cfg.BufferSize > 0 {
		opts.BufferSize = cfg.BufferSize
	}
	if cfg.Workers > 0 {
		opts.Workers = cfg.Workers
	}
	if cfg.RetryLimit >= 0 {
		opts.RetryLimit = cfg.RetryLimit
	}
	opts.Resume = cfg.Resume
	return opts
}

func (opts FileOpOptions) copyOptions() fs.CopyOptions {
	return fs.CopyOptions{
		Context:        opts.Context,
		ConflictPolicy: opts.ConflictPolicy,
		DryRun:         opts.DryRun,
		BufferSize:     opts.BufferSize,
		RetryLimit:     opts.RetryLimit,
	}
}

type JobProgressMsg struct {
	JobID               string
	Completed           int
	Total               int
	BytesProcessed      int64
	TotalBytes          int64
	CurrentFile         string
	SpeedBytesPerSec    float64
	ETASeconds          int64
	CrossDeviceFallback bool
	Warning             string
}

type JobDoneMsg struct {
	JobID      string
	Err        error
	Progress   JobProgressMsg
	Incomplete []jobItem
	// AppliedSources lists items whose copy/move changed the destination.
	AppliedSources      []string
	MovedSources        []string
	MovedPaths          []MovedPath
	UndoMoves           []MovedPath
	UndoSources         []os.FileInfo
	UndoKinds           []string
	UndoBackups         []*fs.TrashEntry
	UndoBackupInfos     []os.FileInfo
	UndoBackupIDs       []fileIdentity
	UndoCopies          []MovedPath
	UndoCopySources     []os.FileInfo
	UndoCopyBackups     []*fs.TrashEntry
	UndoCopyBackupInfos []os.FileInfo
	UndoCopyBackupIDs   []fileIdentity
	Failures            []JobFailure
	Warnings            []string
	Skipped             int
	Fallbacks           int
}

type MovedPath struct {
	Source      string
	Destination string
}

type copyUndoOutput struct {
	Destination string
	SourceInfo  os.FileInfo
	Backup      *fs.TrashEntry
	BackupInfo  os.FileInfo
	BackupID    fileIdentity
}

type JobFailure struct {
	Source      string
	Destination string
	Error       string
}

type JobWrapperMsg struct {
	Msg tea.Msg
	Sub chan tea.Msg
}

type JobCheckMsg struct {
	JobID string
	Sub   chan tea.Msg
}

type jobCheckpoint struct {
	Completed map[string]completedJobItem `json:"completed"`
}

var checkpointStore sync.Mutex

type completedJobItem struct {
	Destination         string         `json:"destination"`
	Bytes               int64          `json:"bytes"`
	Size                int64          `json:"size"`
	ModTimeNS           int64          `json:"mod_time_ns"`
	Mode                uint32         `json:"mode"`
	LinkTarget          string         `json:"link_target,omitempty"`
	Tree                string         `json:"tree,omitempty"`
	Identity            fileIdentity   `json:"identity,omitempty"`
	Overwritten         bool           `json:"overwritten,omitempty"`
	CrossDeviceFallback bool           `json:"cross_device_fallback,omitempty"`
	BackupTrashEntry    *fs.TrashEntry `json:"backup_trash_entry,omitempty"`
	BackupIdentity      fileIdentity   `json:"backup_identity,omitempty"`
	CreatedDestination  bool           `json:"created_destination,omitempty"`
}

func waitForJob(sub chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		select {
		case msg, ok := <-sub:
			if !ok {
				return JobWrapperMsg{Msg: nil, Sub: sub}
			}
			return JobWrapperMsg{Msg: msg, Sub: sub}
		case <-time.After(50 * time.Millisecond):
			return JobCheckMsg{Sub: sub}
		}
	}
}

func sendJobProgress(sub chan tea.Msg, msg JobProgressMsg) {
	select {
	case sub <- msg:
	default:
	}
}

func sendJobDone(sub chan tea.Msg, msg JobDoneMsg) {
	for {
		select {
		case sub <- msg:
			return
		default:
		}
		// Completion is authoritative; stale progress is expendable if the
		// consumer has stopped polling (for example, while the app is quitting).
		select {
		case <-sub:
		default:
		}
	}
}

type jobItem struct {
	src string
	dst string
}

func getTotalSize(ctx context.Context, items []jobItem) int64 {
	var total int64
	for _, item := range items {
		if ctx.Err() != nil {
			break
		}
		if item.src == "" {
			continue
		}
		total += pathSize(ctx, item.src)
	}
	return total
}

func pathSize(ctx context.Context, path string) int64 {
	if ctx.Err() != nil {
		return 0
	}
	info, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if info.IsDir() {
		var total int64
		_ = filepath.Walk(path, func(current string, fi os.FileInfo, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr == nil && fi != nil && fi.Mode().IsRegular() {
				total += fi.Size()
			}
			return nil
		})
		return total
	}
	return info.Size()
}

func startJobWithTargets(action string, items []jobItem, opts FileOpOptions) (*models.Job, tea.Cmd) {
	if len(items) == 0 {
		return nil, nil
	}
	if opts.Workers <= 0 {
		opts.Workers = 1
	}
	if opts.Workers > maxFileOpWorkers {
		opts.Workers = maxFileOpWorkers
	}
	if opts.RetryLimit < 0 {
		opts.RetryLimit = 0
	}
	jobID := fmt.Sprintf("job-%d", time.Now().UnixNano())
	parent := opts.Context
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	opts.Context = ctx
	job := &models.Job{
		ID:             jobID,
		Action:         action,
		Total:          len(items),
		Status:         models.JobStatusRunning,
		StartedAt:      time.Now().Unix(),
		DryRun:         opts.DryRun,
		ConflictPolicy: string(opts.ConflictPolicy),
		BufferSize:     opts.BufferSize,
		Workers:        opts.Workers,
		RetryLimit:     opts.RetryLimit,
		Resume:         opts.Resume,
		FromPaste:      opts.FromPaste,
		Cancel:         cancel,
	}

	sub := make(chan tea.Msg, 64)
	done := make(chan struct{})
	job.Done = done
	signature := jobSignature(action, items, opts)
	resumeEnabled := opts.Resume && !opts.DryRun
	go func() {
		defer close(done)
		defer close(sub)

		checkpoint := jobCheckpoint{Completed: map[string]completedJobItem{}}
		var checkpointLoadWarning string
		var releaseCheckpointLease func() error
		if resumeEnabled {
			var lockErr error
			releaseCheckpointLease, lockErr = acquireCheckpointLease(ctx, signature)
			if lockErr != nil {
				checkpointLoadWarning = "Resume checkpoint could not be locked; proceeding without resume: " + lockErr.Error()
				resumeEnabled = false
			} else {
				defer func() {
					if releaseCheckpointLease != nil {
						_ = releaseCheckpointLease()
					}
				}()
			}
		}
		totalBytes := getTotalSize(ctx, items)
		if resumeEnabled {
			var loadErr error
			checkpoint, loadErr = loadJobCheckpoint(signature)
			if loadErr != nil {
				checkpointLoadWarning = "Resume checkpoint could not be loaded; verifying every item: " + loadErr.Error()
			}
		}
		completed := 0
		completedItems := make([]bool, len(items))
		appliedItems := make([]bool, len(items))
		movedItems := make([]bool, len(items))
		moveDestinations := make([]string, len(items))
		copyDestinations := make([]string, len(items))
		undoableMoves := make([]bool, len(items))
		undoSources := make([]os.FileInfo, len(items))
		undoKinds := make([]string, len(items))
		undoBackups := make([]*fs.TrashEntry, len(items))
		undoBackupInfos := make([]os.FileInfo, len(items))
		undoBackupIDs := make([]fileIdentity, len(items))
		undoCopySources := make([]os.FileInfo, len(items))
		undoableCopies := make([]bool, len(items))
		undoCopyExtras := make([][]copyUndoOutput, len(items))
		undoCopyBackups := make([]*fs.TrashEntry, len(items))
		undoCopyBackupInfos := make([]os.FileInfo, len(items))
		undoCopyBackupIDs := make([]fileIdentity, len(items))
		itemErrors := make([]error, len(items))
		processedBytes := int64(0)
		inFlightBytes := int64(0)
		transferredBytes := int64(0)
		pending := make([]indexedJobItem, 0, len(items))
		for index, item := range items {
			if ctx.Err() != nil {
				for remaining := index; remaining < len(items); remaining++ {
					pending = append(pending, indexedJobItem{index: remaining, item: items[remaining]})
				}
				break
			}
			entry, ok := checkpoint.Completed[jobKey(item)]
			if resumeEnabled && ok && completedItemStillValid(ctx, action, item, entry) {
				if ctx.Err() != nil {
					for remaining := index; remaining < len(items); remaining++ {
						pending = append(pending, indexedJobItem{index: remaining, item: items[remaining]})
					}
					break
				}
				completed++
				completedItems[index] = true
				appliedItems[index] = true
				if action == "move" {
					movedItems[index] = true
					moveDestinations[index] = entry.Destination
					if entry.Identity.Strong && !entry.Overwritten && entry.BackupTrashEntry == nil {
						if info, statErr := lstatForUndo(entry.Destination); statErr == nil {
							undoableMoves[index] = true
							undoSources[index] = info
							undoKinds[index] = "rename"
							if entry.CrossDeviceFallback {
								undoKinds[index] = "move"
							}
						}
					} else if entry.Identity.Strong && entry.BackupTrashEntry != nil {
						if info, statErr := lstatForUndo(entry.Destination); statErr == nil {
							backupInfo, backupID, valid := completedBackupEvidence(entry)
							if valid {
								undoableMoves[index] = true
								undoSources[index] = info
								undoKinds[index] = "overwrite-move"
								undoBackups[index] = entry.BackupTrashEntry
								undoBackupInfos[index] = backupInfo
								undoBackupIDs[index] = backupID
							}
						}
					}
				} else if action == "copy" && entry.Identity.Strong && entry.CreatedDestination && !entry.Overwritten {
					if info, statErr := lstatForUndo(entry.Destination); statErr == nil {
						if entry.BackupTrashEntry == nil {
							undoableCopies[index] = true
							undoCopySources[index] = info
							copyDestinations[index] = entry.Destination
						} else if backupInfo, backupID, valid := completedBackupEvidence(entry); valid {
							undoableCopies[index] = true
							undoCopySources[index] = info
							copyDestinations[index] = entry.Destination
							undoCopyBackups[index] = entry.BackupTrashEntry
							undoCopyBackupInfos[index] = backupInfo
							undoCopyBackupIDs[index] = backupID
						}
					}
				}
				processedBytes += entry.Bytes
				continue
			}
			delete(checkpoint.Completed, jobKey(item))
			pending = append(pending, indexedJobItem{index: index, item: item})
		}
		if processedBytes > totalBytes {
			totalBytes = processedBytes
		}
		start := time.Now()
		lastProgress := time.Time{}
		skipped := 0
		fallbacks := 0
		var mu sync.Mutex
		var checkpointWriteWarning, checkpointEvidenceWarning string
		workerCount := min(opts.Workers, len(pending))
		if workerCount < 1 && len(pending) > 0 {
			workerCount = 1
		}

		tasks := make(chan indexedJobItem)
		var wg sync.WaitGroup

		process := func(item jobItem, onProgress func(int64)) (fs.OperationOutcome, int64, error) {
			if action != "copy" && action != "move" {
				return fs.OperationOutcome{}, 0, fmt.Errorf("unsupported file operation %q", action)
			}
			if item.src == "" || item.dst == "" {
				return fs.OperationOutcome{}, 0, fmt.Errorf("source and destination paths are required")
			}
			itemSize := pathSize(ctx, item.src)
			var outcome fs.OperationOutcome
			var err error
			for attempt := 0; attempt <= opts.RetryLimit; attempt++ {
				if err := ctx.Err(); err != nil {
					return outcome, itemSize, err
				}
				attemptBytes := int64(0)
				copyOpts := opts.copyOptions()
				copyOpts.Progress = func(delta int64) {
					attemptBytes += delta
					onProgress(delta)
				}
				outcome, err = executeJobItem(action, item, copyOpts)
				if attemptBytes > 0 {
					onProgress(-attemptBytes)
				}
				if err == nil {
					return outcome, itemSize, nil
				}
				if errors.Is(err, context.Canceled) {
					return outcome, itemSize, err
				}
				if attempt < opts.RetryLimit {
					select {
					case <-ctx.Done():
						return outcome, itemSize, ctx.Err()
					case <-time.After(time.Duration(100*(attempt+1)) * time.Millisecond):
					}
				}
			}
			return outcome, itemSize, err
		}

		worker := func() {
			defer wg.Done()
			for task := range tasks {
				if ctx.Err() != nil {
					return
				}
				item := task.item
				var sourceIdentity os.FileInfo
				if action == "move" || (action == "copy" && !opts.DryRun && opts.ConflictPolicy == fs.ConflictOverwrite) {
					sourceIdentity, _ = lstatForUndo(item.src)
				}
				onProgress := func(delta int64) {
					mu.Lock()
					inFlightBytes += delta
					if delta > 0 {
						transferredBytes += delta
					}
					if delta > 0 && time.Since(lastProgress) >= 100*time.Millisecond {
						lastProgress = time.Now()
						elapsed := time.Since(start).Seconds()
						speed := speedBytesPerSecond(transferredBytes, elapsed)
						progressBytes := min(processedBytes+inFlightBytes, totalBytes)
						sendJobProgress(sub, JobProgressMsg{JobID: jobID, Completed: completed, Total: len(items), BytesProcessed: progressBytes, TotalBytes: totalBytes, CurrentFile: item.src, SpeedBytesPerSec: speed, ETASeconds: etaSeconds(totalBytes, progressBytes, speed)})
					}
					mu.Unlock()
				}
				var backup *fs.TrashEntry
				var outcome fs.OperationOutcome
				var itemBytes int64
				var err error
				var mergeUndoCandidates []string
				var mergeOverwriteCandidates []string
				var mergeBackups []*fs.TrashEntry
				mergeUndoPlan := false
				mergeProcessStarted := false
				if action == "copy" && !opts.DryRun && opts.ConflictPolicy == fs.ConflictOverwrite {
					if sourceInfo, statErr := os.Lstat(item.src); statErr == nil && sourceInfo.IsDir() {
						if destinationInfo, destinationErr := os.Lstat(item.dst); destinationErr == nil && destinationInfo.IsDir() {
							if added, overwritten, safe, scanErr := findUndoableMergeOutputs(item.src, item.dst); scanErr == nil && safe {
								mergeUndoCandidates = added
								mergeOverwriteCandidates = overwritten
								mergeUndoPlan = true
							}
						}
					}
				}
				if mergeUndoPlan {
					for _, path := range mergeOverwriteCandidates {
						entry, backupErr := fs.TrashWithResult(path)
						if backupErr != nil {
							err = fmt.Errorf("preserve overwritten merge child %q: %w", path, backupErr)
							break
						}
						mergeBackups = append(mergeBackups, &entry)
					}
					if err != nil && len(mergeBackups) > 0 {
						if rollbackErr := restoreMergeBackups(mergeBackups); rollbackErr != nil {
							err = errors.Join(err, rollbackErr)
						} else {
							mergeBackups = nil
						}
					}
				}
				if err == nil && (action == "move" || action == "copy") && !opts.DryRun && opts.ConflictPolicy == fs.ConflictOverwrite {
					backup, err = trashOverwrittenRegularDestination(sourceIdentity, item)
				}
				if err == nil {
					mergeProcessStarted = mergeUndoPlan
					outcome, itemBytes, err = process(item, onProgress)
				} else {
					itemBytes = pathSize(ctx, item.src)
				}
				if mergeUndoPlan && (err != nil || outcome.Skipped || outcome.DryRun) {
					mergeOutputs := append(append([]string(nil), mergeUndoCandidates...), mergeOverwriteCandidates...)
					if rollbackErr := rollbackDirectoryMerge(mergeOutputs, mergeBackups, mergeProcessStarted); rollbackErr != nil {
						err = errors.Join(err, rollbackErr)
					} else {
						mergeBackups = nil
					}
				}
				if backup != nil && (err != nil || outcome.Skipped || outcome.DryRun) {
					if restoreErr := fs.RestoreTrashEntry(backup.TrashedPath); restoreErr == nil {
						backup = nil
					} else {
						preserveErr := fmt.Errorf("previous destination remains in Trash at %s: %w", backup.TrashedPath, restoreErr)
						if err != nil {
							err = errors.Join(err, preserveErr)
						} else {
							err = preserveErr
						}
					}
				}
				var evidence completedJobItem
				var evidenceErr error
				if err == nil && resumeEnabled && !outcome.Skipped {
					evidence, evidenceErr = completedItemEvidence(ctx, item, outcome, itemBytes, backup)
				}
				var undoSource os.FileInfo
				undoable := false
				if err == nil && action == "move" && !outcome.Skipped && !outcome.DryRun && (!outcome.Overwritten || backup != nil) {
					destination := outcome.ResolvedDestination
					if destination == "" {
						destination = item.dst
					}
					var undoErr error
					undoSource, undoErr = lstatForUndo(destination)
					if outcome.CrossDeviceFallback {
						_, sourceErr := os.Lstat(item.src)
						undoable = undoErr == nil && errors.Is(sourceErr, os.ErrNotExist)
					} else {
						undoable = undoErr == nil && sourceIdentity != nil && os.SameFile(sourceIdentity, undoSource)
					}
					if undoable && backup != nil {
						undoBackupInfos[task.index], undoErr = lstatForUndo(backup.TrashedPath)
						if undoErr != nil {
							undoable = false
						} else {
							undoBackupIDs[task.index], _ = identityForPath(backup.TrashedPath, undoBackupInfos[task.index])
						}
					}
				}
				if err == nil && action == "copy" && !outcome.Skipped && !outcome.DryRun && !outcome.Overwritten && outcome.CreatedDestination {
					destination := outcome.ResolvedDestination
					if destination == "" {
						destination = item.dst
					}
					var copyErr error
					undoCopySources[task.index], copyErr = lstatForUndo(destination)
					undoableCopies[task.index] = copyErr == nil
					copyDestinations[task.index] = destination
					if undoableCopies[task.index] && backup != nil {
						undoCopyBackups[task.index] = backup
						undoCopyBackupInfos[task.index], copyErr = lstatForUndo(backup.TrashedPath)
						if copyErr != nil {
							undoableCopies[task.index] = false
						} else {
							undoCopyBackupIDs[task.index], _ = identityForPath(backup.TrashedPath, undoCopyBackupInfos[task.index])
						}
					}
				}
				if err == nil && action == "copy" && mergeUndoPlan && len(mergeUndoCandidates)+len(mergeOverwriteCandidates) > 0 && !outcome.Skipped && !outcome.DryRun && !outcome.Overwritten {
					mergeOutputs := append(append([]string(nil), mergeUndoCandidates...), mergeOverwriteCandidates...)
					backupByPath := make(map[string]*fs.TrashEntry, len(mergeOverwriteCandidates))
					for _, saved := range mergeBackups {
						if saved != nil {
							backupByPath[filepath.Clean(saved.OriginalPath)] = saved
						}
					}
					for _, candidate := range mergeOutputs {
						info, statErr := lstatForUndo(candidate)
						if statErr != nil {
							undoCopyExtras[task.index] = nil
							break
						}
						outputID, identityErr := identityForPath(candidate, info)
						if identityErr != nil || !outputID.Strong {
							undoCopyExtras[task.index] = nil
							break
						}
						output := copyUndoOutput{Destination: candidate, SourceInfo: info}
						if saved := backupByPath[filepath.Clean(candidate)]; saved != nil {
							backupInfo, backupErr := lstatForUndo(saved.TrashedPath)
							backupID, identityErr := identityForPath(saved.TrashedPath, backupInfo)
							if backupErr != nil || identityErr != nil || !backupID.Strong {
								undoCopyExtras[task.index] = nil
								break
							}
							output.Backup = saved
							output.BackupInfo = backupInfo
							output.BackupID = backupID
						}
						undoCopyExtras[task.index] = append(undoCopyExtras[task.index], output)
					}
					if len(undoCopyExtras[task.index]) > 0 {
						first := undoCopyExtras[task.index][0]
						undoCopyExtras[task.index] = undoCopyExtras[task.index][1:]
						undoCopySources[task.index] = first.SourceInfo
						copyDestinations[task.index] = first.Destination
						undoCopyBackups[task.index] = first.Backup
						undoCopyBackupInfos[task.index] = first.BackupInfo
						undoCopyBackupIDs[task.index] = first.BackupID
						undoableCopies[task.index] = true
					}
				}
				mu.Lock()
				if outcome.Skipped {
					skipped++
				}
				if outcome.CrossDeviceFallback {
					fallbacks++
				}
				if err != nil {
					itemErrors[task.index] = err
				}

				if err == nil {
					completed++
					completedItems[task.index] = true
					appliedItems[task.index] = !outcome.Skipped && !outcome.DryRun
					movedItems[task.index] = action == "move" && !outcome.Skipped && !outcome.DryRun
					if movedItems[task.index] {
						moveDestinations[task.index] = outcome.ResolvedDestination
						if moveDestinations[task.index] == "" {
							moveDestinations[task.index] = item.dst
						}
					}
					undoableMoves[task.index] = undoable
					undoSources[task.index] = undoSource
					if undoable {
						if backup != nil {
							undoKinds[task.index] = "overwrite-move"
							undoBackups[task.index] = backup
						} else {
							undoKinds[task.index] = "rename"
							if outcome.CrossDeviceFallback {
								undoKinds[task.index] = "move"
							}
						}
					}
					processedBytes += itemBytes
					if resumeEnabled && !outcome.Skipped && evidenceErr == nil {
						checkpoint.Completed[jobKey(item)] = evidence
						if err := persistCheckpoint(signature, checkpoint); err != nil {
							checkpointWriteWarning = "Resume checkpoint could not be saved: " + err.Error()
						} else {
							checkpointWriteWarning = ""
						}
					} else if resumeEnabled && !outcome.Skipped && evidenceErr != nil && checkpointEvidenceWarning == "" {
						checkpointEvidenceWarning = "Resume checkpoint could not be verified: " + evidenceErr.Error()
					}
				}
				elapsed := time.Since(start).Seconds()
				speed := speedBytesPerSecond(transferredBytes, elapsed)
				progressBytes := min(processedBytes+inFlightBytes, totalBytes)
				subProgress := JobProgressMsg{JobID: jobID, Completed: completed, Total: len(items), BytesProcessed: progressBytes, TotalBytes: totalBytes, CurrentFile: item.src, SpeedBytesPerSec: speed, ETASeconds: etaSeconds(totalBytes, progressBytes, speed), CrossDeviceFallback: outcome.CrossDeviceFallback}
				if outcome.Reason != "" {
					subProgress.Warning = outcome.Reason
				}
				sendJobProgress(sub, subProgress)
				mu.Unlock()
			}
		}

		for i := 0; i < workerCount; i++ {
			wg.Add(1)
			go worker()
		}

	dispatch:
		for _, item := range pending {
			select {
			case <-ctx.Done():
				break dispatch
			case tasks <- item:
			}
		}
		close(tasks)
		wg.Wait()
		progress := JobProgressMsg{JobID: jobID, Completed: completed, Total: len(items), BytesProcessed: min(processedBytes, totalBytes), TotalBytes: totalBytes, SpeedBytesPerSec: speedBytesPerSecond(transferredBytes, time.Since(start).Seconds())}
		failures := make([]JobFailure, 0)
		var firstErr error
		incomplete := make([]jobItem, 0, len(items)-completed)
		movedSources := make([]string, 0)
		appliedSources := make([]string, 0)
		movedPaths := make([]MovedPath, 0)
		undoMoves := make([]MovedPath, 0)
		moveUndoSources := make([]os.FileInfo, 0)
		moveUndoKinds := make([]string, 0)
		moveUndoBackups := make([]*fs.TrashEntry, 0)
		moveUndoBackupInfos := make([]os.FileInfo, 0)
		moveUndoBackupIDs := make([]fileIdentity, 0)
		undoCopies := make([]MovedPath, 0)
		copyUndoSources := make([]os.FileInfo, 0)
		copyUndoBackups := make([]*fs.TrashEntry, 0)
		copyUndoBackupInfos := make([]os.FileInfo, 0)
		copyUndoBackupIDs := make([]fileIdentity, 0)
		for index, item := range items {
			if itemErrors[index] != nil {
				if firstErr == nil {
					firstErr = itemErrors[index]
				}
				failures = append(failures, JobFailure{Source: item.src, Destination: item.dst, Error: itemErrors[index].Error()})
			}
			if !completedItems[index] {
				incomplete = append(incomplete, item)
			}
			if appliedItems[index] {
				appliedSources = append(appliedSources, item.src)
				if action == "copy" && undoableCopies[index] && undoCopySources[index] != nil {
					undoCopies = append(undoCopies, MovedPath{Source: item.src, Destination: copyDestinations[index]})
					copyUndoSources = append(copyUndoSources, undoCopySources[index])
					copyUndoBackups = append(copyUndoBackups, undoCopyBackups[index])
					copyUndoBackupInfos = append(copyUndoBackupInfos, undoCopyBackupInfos[index])
					copyUndoBackupIDs = append(copyUndoBackupIDs, undoCopyBackupIDs[index])
					for _, extra := range undoCopyExtras[index] {
						undoCopies = append(undoCopies, MovedPath{Source: item.src, Destination: extra.Destination})
						copyUndoSources = append(copyUndoSources, extra.SourceInfo)
						copyUndoBackups = append(copyUndoBackups, extra.Backup)
						copyUndoBackupInfos = append(copyUndoBackupInfos, extra.BackupInfo)
						copyUndoBackupIDs = append(copyUndoBackupIDs, extra.BackupID)
					}
				}
			}
			if movedItems[index] {
				movedSources = append(movedSources, item.src)
				movedPaths = append(movedPaths, MovedPath{Source: item.src, Destination: moveDestinations[index]})
				if undoableMoves[index] && undoSources[index] != nil {
					undoMoves = append(undoMoves, MovedPath{Source: item.src, Destination: moveDestinations[index]})
					moveUndoSources = append(moveUndoSources, undoSources[index])
					moveUndoKinds = append(moveUndoKinds, undoKinds[index])
					moveUndoBackups = append(moveUndoBackups, undoBackups[index])
					moveUndoBackupInfos = append(moveUndoBackupInfos, undoBackupInfos[index])
					moveUndoBackupIDs = append(moveUndoBackupIDs, undoBackupIDs[index])
				}
			}
		}
		var lastErr error
		if len(failures) > 0 {
			first := failures[0]
			lastErr = fmt.Errorf("%d item(s) failed; first %q → %q: %w", len(failures), first.Source, first.Destination, firstErr)
		}
		if ctx.Err() != nil && completed < len(items) {
			lastErr = errors.Join(lastErr, ctx.Err())
		}
		warnings := make([]string, 0, 1)
		if checkpointLoadWarning != "" {
			warnings = append(warnings, checkpointLoadWarning)
		}
		if checkpointWriteWarning != "" {
			warnings = append(warnings, checkpointWriteWarning)
		}
		if checkpointEvidenceWarning != "" {
			warnings = append(warnings, checkpointEvidenceWarning)
		}
		if lastErr == nil && resumeEnabled {
			if path := jobCheckpointPath(signature); path != "" {
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					warnings = append(warnings, "Resume checkpoint could not be removed: "+err.Error())
				}
			}
		}
		if releaseCheckpointLease != nil {
			if err := releaseCheckpointLease(); err != nil {
				warnings = append(warnings, "Resume checkpoint lock could not be released: "+err.Error())
			}
			releaseCheckpointLease = nil
		}
		cancel()
		sendJobDone(sub, JobDoneMsg{JobID: jobID, Err: lastErr, Progress: progress, Incomplete: incomplete, AppliedSources: appliedSources, MovedSources: movedSources, MovedPaths: movedPaths, UndoMoves: undoMoves, UndoSources: moveUndoSources, UndoKinds: moveUndoKinds, UndoBackups: moveUndoBackups, UndoBackupInfos: moveUndoBackupInfos, UndoBackupIDs: moveUndoBackupIDs, UndoCopies: undoCopies, UndoCopySources: copyUndoSources, UndoCopyBackups: copyUndoBackups, UndoCopyBackupInfos: copyUndoBackupInfos, UndoCopyBackupIDs: copyUndoBackupIDs, Failures: failures, Warnings: warnings, Skipped: skipped, Fallbacks: fallbacks})
	}()

	return job, waitForJob(sub)
}

type indexedJobItem struct {
	index int
	item  jobItem
}

func executeJobItem(action string, item jobItem, copyOpts fs.CopyOptions) (fs.OperationOutcome, error) {
	if action == "move" {
		return fs.MoveWithOptions(item.src, item.dst, copyOpts)
	}
	info, err := os.Lstat(item.src)
	if err != nil {
		return fs.OperationOutcome{}, err
	}
	if info.IsDir() {
		return fs.CopyDirWithOptions(item.src, item.dst, copyOpts)
	}
	return fs.CopyWithOptions(item.src, item.dst, copyOpts)
}

func jobSignature(action string, items []jobItem, opts FileOpOptions) string {
	hasher := sha1.New()
	_, _ = hasher.Write([]byte(action))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(opts.ConflictPolicy))
	_, _ = hasher.Write([]byte{0})
	_, _ = hasher.Write([]byte(fmt.Sprintf("%t:%t:%d:%d:%d", opts.DryRun, opts.Resume, opts.BufferSize, opts.Workers, opts.RetryLimit)))
	for _, item := range items {
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(item.src))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write([]byte(item.dst))
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func jobKey(item jobItem) string {
	return item.src + "\x00" + item.dst
}

func trashOverwrittenRegularDestination(sourceInfo os.FileInfo, item jobItem) (*fs.TrashEntry, error) {
	if sourceInfo == nil || !sourceInfo.Mode().IsRegular() {
		return nil, nil
	}
	destinationInfo, err := os.Lstat(item.dst)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !destinationInfo.Mode().IsRegular() || os.SameFile(sourceInfo, destinationInfo) {
		return nil, nil
	}
	entry, err := fs.TrashWithResult(item.dst)
	if err != nil {
		return nil, fmt.Errorf("preserve overwritten destination %q: %w", item.dst, err)
	}
	return &entry, nil
}

func restoreMergeBackups(backups []*fs.TrashEntry) error {
	var restoreErr error
	for index := len(backups) - 1; index >= 0; index-- {
		entry := backups[index]
		if entry == nil {
			continue
		}
		if err := fs.RestoreTrashEntry(entry.TrashedPath); err != nil {
			restoreErr = errors.Join(restoreErr, fmt.Errorf("restore previous merge child %q from Trash at %s: %w", entry.OriginalPath, entry.TrashedPath, err))
		}
	}
	return restoreErr
}

func rollbackDirectoryMerge(outputs []string, backups []*fs.TrashEntry, removeOutputs bool) error {
	var rollbackErr error
	if removeOutputs {
		for _, path := range outputs {
			if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("inspect partial merge output %q: %w", path, err))
				continue
			}
			if _, err := fs.TrashWithResult(path); err != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("move partial merge output %q to Trash: %w", path, err))
			}
		}
	}
	if err := restoreMergeBackups(backups); err != nil {
		rollbackErr = errors.Join(rollbackErr, err)
	}
	return rollbackErr
}

// findUndoableMergeOutputs lists the topmost paths a directory merge adds and
// regular files it replaces. Other collision shapes are excluded because they
// cannot yet be backed up and restored without changing directory semantics.
func findUndoableMergeOutputs(source, destination string) (added, overwritten []string, safe bool, err error) {
	var visit func(string, string) (bool, error)
	visit = func(srcDir, dstDir string) (bool, error) {
		entries, err := os.ReadDir(srcDir)
		if err != nil {
			return false, err
		}
		for _, entry := range entries {
			sourcePath := filepath.Join(srcDir, entry.Name())
			destinationPath := filepath.Join(dstDir, entry.Name())
			sourceInfo, err := os.Lstat(sourcePath)
			if err != nil {
				return false, err
			}
			destinationInfo, err := os.Lstat(destinationPath)
			if errors.Is(err, os.ErrNotExist) {
				added = append(added, destinationPath)
				continue
			}
			if err != nil {
				return false, err
			}
			if sourceInfo.IsDir() && destinationInfo.IsDir() {
				if safe, err := visit(sourcePath, destinationPath); err != nil || !safe {
					return safe, err
				}
				continue
			}
			if sourceInfo.Mode().IsRegular() && destinationInfo.Mode().IsRegular() && !os.SameFile(sourceInfo, destinationInfo) {
				overwritten = append(overwritten, destinationPath)
				continue
			}
			return false, nil
		}
		return true, nil
	}
	safe, err = visit(source, destination)
	return added, overwritten, safe, err
}

func completedBackupEvidence(entry completedJobItem) (os.FileInfo, fileIdentity, bool) {
	if entry.BackupTrashEntry == nil || !entry.BackupIdentity.Strong {
		return nil, fileIdentity{}, false
	}
	info, err := lstatForUndo(entry.BackupTrashEntry.TrashedPath)
	if err != nil {
		return nil, fileIdentity{}, false
	}
	identity, err := identityForPath(entry.BackupTrashEntry.TrashedPath, info)
	if err != nil || !entry.BackupIdentity.matches(identity) {
		return nil, fileIdentity{}, false
	}
	return info, identity, true
}

func completedItemEvidence(ctx context.Context, item jobItem, outcome fs.OperationOutcome, bytes int64, backups ...*fs.TrashEntry) (completedJobItem, error) {
	if err := ctx.Err(); err != nil {
		return completedJobItem{}, err
	}
	destination := outcome.ResolvedDestination
	if destination == "" {
		destination = item.dst
	}
	info, err := os.Lstat(destination)
	if err != nil {
		return completedJobItem{}, err
	}
	entry := completedJobItem{
		Destination: destination, Bytes: bytes, Size: info.Size(),
		ModTimeNS: info.ModTime().UnixNano(), Mode: uint32(info.Mode()),
		Overwritten: outcome.Overwritten, CrossDeviceFallback: outcome.CrossDeviceFallback,
		CreatedDestination: outcome.CreatedDestination,
	}
	if identity, identityErr := identityForPath(destination, info); identityErr == nil {
		entry.Identity = identity
	}
	if len(backups) > 0 && backups[0] != nil {
		backup := *backups[0]
		entry.BackupTrashEntry = &backup
		if backupInfo, backupErr := lstatForUndo(backup.TrashedPath); backupErr == nil {
			entry.BackupIdentity, _ = identityForPath(backup.TrashedPath, backupInfo)
		}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		entry.LinkTarget, err = os.Readlink(destination)
	} else if info.IsDir() {
		entry.Tree, err = fs.DirectoryFingerprintContext(ctx, destination)
	}
	return entry, err
}

func completedItemStillValid(ctx context.Context, action string, item jobItem, entry completedJobItem) bool {
	if ctx.Err() != nil {
		return false
	}
	if entry.Destination == "" {
		return false // Legacy checkpoints did not record what was actually created.
	}
	info, err := os.Lstat(entry.Destination)
	if err != nil || info.Size() != entry.Size || info.ModTime().UnixNano() != entry.ModTimeNS || uint32(info.Mode()) != entry.Mode {
		return false
	}
	if entry.Identity.Strong {
		identity, identityErr := identityForPath(entry.Destination, info)
		if identityErr != nil || !entry.Identity.matches(identity) {
			return false
		}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(entry.Destination)
		if err != nil || target != entry.LinkTarget {
			return false
		}
	}
	if info.IsDir() {
		fingerprint, err := fs.DirectoryFingerprintContext(ctx, entry.Destination)
		if err != nil || fingerprint != entry.Tree {
			return false
		}
	}
	if action == "move" {
		_, err := os.Lstat(item.src)
		return os.IsNotExist(err)
	}
	return pathsHaveSameContent(ctx, item.src, entry.Destination)
}

func pathsHaveSameContent(ctx context.Context, src, dst string) bool {
	if ctx.Err() != nil {
		return false
	}
	first, err := os.Lstat(src)
	if err != nil {
		return false
	}
	second, err := os.Lstat(dst)
	if err != nil || first.Mode().Type() != second.Mode().Type() {
		return false
	}
	if first.Mode()&os.ModeSymlink != 0 {
		left, leftErr := os.Readlink(src)
		right, rightErr := os.Readlink(dst)
		return leftErr == nil && rightErr == nil && left == right
	}
	if first.IsDir() {
		left, leftErr := readDirEntries(ctx, src)
		right, rightErr := readDirEntries(ctx, dst)
		if leftErr != nil || rightErr != nil || len(left) != len(right) {
			return false
		}
		for i := range left {
			if ctx.Err() != nil || left[i].Name() != right[i].Name() || !pathsHaveSameContent(ctx, filepath.Join(src, left[i].Name()), filepath.Join(dst, right[i].Name())) {
				return false
			}
		}
		return true
	}
	if !first.Mode().IsRegular() || first.Size() != second.Size() {
		return false
	}
	left, leftErr := fileDigest(ctx, src)
	right, rightErr := fileDigest(ctx, dst)
	return leftErr == nil && rightErr == nil && cryptosubtle.ConstantTimeCompare(left[:], right[:]) == 1
}

func readDirEntries(ctx context.Context, path string) ([]os.DirEntry, error) {
	directory, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	entries := make([]os.DirEntry, 0)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch, err := directory.ReadDir(128)
		entries = append(entries, batch...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	return entries, nil
}

func fileDigest(ctx context.Context, path string) ([sha256.Size]byte, error) {
	var result [sha256.Size]byte
	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()
	h := sha256.New()
	buffer := make([]byte, 128*1024)
	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		count, err := f.Read(buffer)
		if count > 0 {
			_, _ = h.Write(buffer[:count])
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, err
		}
	}
	copy(result[:], h.Sum(nil))
	return result, nil
}

func jobCheckpointPath(signature string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ofiles", "job-checkpoints", signature+".json")
}

func loadJobCheckpoint(signature string) (jobCheckpoint, error) {
	checkpointStore.Lock()
	defer checkpointStore.Unlock()
	return loadJobCheckpointLocked(signature)
}

func loadJobCheckpointLocked(signature string) (jobCheckpoint, error) {
	path := jobCheckpointPath(signature)
	checkpoint := jobCheckpoint{Completed: map[string]completedJobItem{}}
	if path == "" {
		return checkpoint, errors.New("cache directory is unavailable")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return checkpoint, nil
		}
		return checkpoint, err
	}
	if err := json.Unmarshal(data, &checkpoint); err != nil {
		return jobCheckpoint{Completed: map[string]completedJobItem{}}, err
	}
	if checkpoint.Completed == nil {
		checkpoint.Completed = map[string]completedJobItem{}
	}
	return checkpoint, nil
}

func persistCheckpoint(signature string, checkpoint jobCheckpoint) error {
	checkpointStore.Lock()
	defer checkpointStore.Unlock()
	return persistCheckpointLocked(signature, checkpoint)
}

func persistCheckpointLocked(signature string, checkpoint jobCheckpoint) error {
	path := jobCheckpointPath(signature)
	if path == "" {
		return errors.New("cache directory is unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	current, loadErr := loadJobCheckpointLocked(signature)
	if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
		// An unreadable or malformed old checkpoint should not prevent the
		// current verified progress from being saved.
		current = jobCheckpoint{Completed: make(map[string]completedJobItem)}
	}
	if current.Completed == nil {
		current.Completed = make(map[string]completedJobItem)
	}
	for key, entry := range checkpoint.Completed {
		current.Completed[key] = entry
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".ofiles-checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

func speedBytesPerSecond(processed int64, elapsedSeconds float64) float64 {
	if elapsedSeconds <= 0 {
		return 0
	}
	return float64(processed) / elapsedSeconds
}

func etaSeconds(totalBytes, processedBytes int64, speed float64) int64 {
	if speed <= 0 || totalBytes <= processedBytes {
		return 0
	}
	remaining := float64(totalBytes - processedBytes)
	return int64(remaining / speed)
}
