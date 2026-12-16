//go:build !linux && !darwin && !windows

package fs

import "os"

func listPlatformMounts() ([]string, error) {
	return []string{string(os.PathSeparator)}, nil
}
