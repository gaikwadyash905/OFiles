//go:build !linux && !darwin && !windows

package ui

import "os"

func platformFileIdentity(_ string, _ os.FileInfo) (uint64, uint64, bool, error) {
	return 0, 0, false, nil
}
