package ui

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

// FileOpOptions configures copy/move job behaviour.
type FileOpOptions struct {
	ConflictPolicy fs.ConflictPolicy
	DryRun         bool
	BufferSize     int
	Workers        int
	RetryLimit     int
	Resume         bool
}

func defaultFileOpOptions() FileOpOptions {
	return FileOpOptions{
		ConflictPolicy: fs.ConflictOverwrite,
		BufferSize:     256 * 1024,
		Workers:        2,
		RetryLimit:     2,
	}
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
	JobID string
	Err   error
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
	Completed map[string]struct{} `json:"completed"`
	Bytes     int64               `json:"bytes"`
	Count     int                 `json:"count"`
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

type jobItem struct {
	src string
	dst string
}

func getTotalSize(items []jobItem) int64 {
	var total int64
	for _, item := range items {
		if item.src == "" {
			continue
		}
		total += pathSize(item.src)
	}
	return total
}

func pathSize(path string) int64 {
	info, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if info.IsDir() {
		var total int64
		_ = filepath.Walk(path, func(current string, fi os.FileInfo, walkErr error) error {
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
	jobID := fmt.Sprintf("job-%d", time.Now().UnixNano())
	totalBytes := getTotalSize(items)
	job := &models.Job{
		ID:             jobID,
		Action:         action,
		Total:          len(items),
		Status:         models.JobStatusRunning,
		TotalBytes:     totalBytes,
		StartedAt:      time.Now().Unix(),
		DryRun:         opts.DryRun,
		ConflictPolicy: string(opts.ConflictPolicy),
		BufferSize:     opts.BufferSize,
		Workers:        opts.Workers,
		RetryLimit:     opts.RetryLimit,
		Resume:         opts.Resume,
	}

	sub := make(chan tea.Msg, 64)
	go func() {
		defer close(sub)

		signature := jobSignature(action, items, opts)
		checkpoint := loadJobCheckpoint(signature)
		completed := checkpoint.Count
		processedBytes := checkpoint.Bytes
		start := time.Now()
		var lastErr error
		var mu sync.Mutex
		workerCount := opts.Workers
		if workerCount <= 0 {
			workerCount = 1
		}

		type task struct {
			index int
			item  jobItem
		}
		tasks := make(chan task)
		var wg sync.WaitGroup

		process := func(item jobItem) (fs.OperationOutcome, int64, error) {
			itemSize := pathSize(item.src)
			var outcome fs.OperationOutcome
			var err error
			for attempt := 0; attempt <= opts.RetryLimit; attempt++ {
				outcome, err = executeJobItem(action, item, opts)
				if err == nil {
					return outcome, itemSize, nil
				}
				if attempt < opts.RetryLimit {
					time.Sleep(time.Duration(100*(attempt+1)) * time.Millisecond)
				}
			}
			return outcome, itemSize, err
		}

		worker := func() {
			defer wg.Done()
			for task := range tasks {
				item := task.item
				if item.src == "" || item.dst == "" || item.src == item.dst {
					mu.Lock()
					completed++
					checkpoint.Count = completed
					checkpoint.Bytes = processedBytes
					persistCheckpoint(signature, checkpoint)
					elapsed := time.Since(start).Seconds()
					speed := speedBytesPerSecond(processedBytes, elapsed)
					subProgress := JobProgressMsg{JobID: jobID, Completed: completed, Total: len(items), BytesProcessed: processedBytes, TotalBytes: totalBytes, CurrentFile: item.src, SpeedBytesPerSec: speed, ETASeconds: etaSeconds(totalBytes, processedBytes, speed)}
					mu.Unlock()
					sendJobProgress(sub, subProgress)
					continue
				}

				outcome, itemBytes, err := process(item)
				mu.Lock()
				if err != nil {
					lastErr = err
				}
				if outcome.CrossDeviceFallback {
					job.Warnings = append(job.Warnings, fmt.Sprintf("cross-device fallback used for %s", item.src))
				}
				if err == nil {
					completed++
					processedBytes += itemBytes
					checkpoint.Count = completed
					checkpoint.Bytes = processedBytes
					if opts.Resume {
						if checkpoint.Completed == nil {
							checkpoint.Completed = map[string]struct{}{}
						}
						checkpoint.Completed[jobKey(item)] = struct{}{}
						persistCheckpoint(signature, checkpoint)
					}
				}
				elapsed := time.Since(start).Seconds()
				speed := speedBytesPerSecond(processedBytes, elapsed)
				subProgress := JobProgressMsg{JobID: jobID, Completed: completed, Total: len(items), BytesProcessed: processedBytes, TotalBytes: totalBytes, CurrentFile: item.src, SpeedBytesPerSec: speed, ETASeconds: etaSeconds(totalBytes, processedBytes, speed), CrossDeviceFallback: outcome.CrossDeviceFallback}
				if outcome.Reason != "" {
					subProgress.Warning = outcome.Reason
				}
				mu.Unlock()
				sendJobProgress(sub, subProgress)
			}
		}

		for i := 0; i < workerCount; i++ {
			wg.Add(1)
			go worker()
		}

		for index, item := range items {
			if opts.Resume {
				if _, ok := checkpoint.Completed[jobKey(item)]; ok {
					mu.Lock()
					completed++
					processedBytes += pathSize(item.src)
					mu.Unlock()
					continue
				}
			}
			tasks <- task{index: index, item: item}
		}
		close(tasks)
		wg.Wait()

		job.Status = models.JobStatusCompleted
		if lastErr != nil {
			job.Status = models.JobStatusFailed
		}
		job.Completed = completed
		job.BytesProcessed = processedBytes
		job.SpeedBytesPerSec = speedBytesPerSecond(processedBytes, time.Since(start).Seconds())
		job.ETASeconds = etaSeconds(totalBytes, processedBytes, job.SpeedBytesPerSec)
		job.CurrentFile = ""
		sub <- JobDoneMsg{JobID: jobID, Err: lastErr}
	}()

	return job, waitForJob(sub)
}

func executeJobItem(action string, item jobItem, opts FileOpOptions) (fs.OperationOutcome, error) {
	copyOpts := opts.copyOptions()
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

func jobCheckpointPath(signature string) string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "ofiles", "job-checkpoints", signature+".json")
}

func loadJobCheckpoint(signature string) jobCheckpoint {
	path := jobCheckpointPath(signature)
	checkpoint := jobCheckpoint{Completed: map[string]struct{}{}}
	if path == "" {
		return checkpoint
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return checkpoint
	}
	var raw struct {
		Completed []string `json:"completed"`
		Bytes     int64    `json:"bytes"`
		Count     int      `json:"count"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return checkpoint
	}
	for _, key := range raw.Completed {
		checkpoint.Completed[key] = struct{}{}
	}
	checkpoint.Bytes = raw.Bytes
	checkpoint.Count = raw.Count
	return checkpoint
}

func persistCheckpoint(signature string, checkpoint jobCheckpoint) {
	path := jobCheckpointPath(signature)
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return
	}
	raw := struct {
		Completed []string `json:"completed"`
		Bytes     int64    `json:"bytes"`
		Count     int      `json:"count"`
	}{Bytes: checkpoint.Bytes, Count: checkpoint.Count}
	for key := range checkpoint.Completed {
		raw.Completed = append(raw.Completed, key)
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0644)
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
