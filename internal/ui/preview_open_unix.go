//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package ui

import (
	"os"
	"syscall"
)

// openPreviewFile avoids hanging the UI worker if a regular file is replaced
// by a FIFO between selection and open. The caller validates the opened file
// itself before reading from it.
func openPreviewFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
