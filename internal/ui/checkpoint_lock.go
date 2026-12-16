package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func acquireCheckpointLease(ctx context.Context, signature string) (func() error, error) {
	checkpointPath := jobCheckpointPath(signature)
	if checkpointPath == "" {
		return nil, errors.New("cache directory is unavailable")
	}
	lockPath := checkpointPath + ".lock"
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			_ = file.Close()
			return nil, err
		}
		locked, err := tryCheckpointFileLock(file)
		if err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("lock resume checkpoint: %w", err)
		}
		if locked {
			return func() error {
				unlockErr := unlockCheckpointFile(file)
				closeErr := file.Close()
				return errors.Join(unlockErr, closeErr)
			}, nil
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			_ = file.Close()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
