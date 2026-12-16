//go:build !linux && !darwin && !windows

package ui

import "os"

func tryCheckpointFileLock(*os.File) (bool, error) { return true, nil }
func unlockCheckpointFile(*os.File) error          { return nil }
