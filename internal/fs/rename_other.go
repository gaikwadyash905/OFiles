//go:build !linux && !darwin && !windows

package fs

import "fmt"

func renameNoReplace(src, dst string) error {
	return fmt.Errorf("safe rename is not supported on this platform")
}
