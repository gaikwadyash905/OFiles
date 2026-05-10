package ui

import (
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
)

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
