//go:build !aix && !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !solaris

package ui

import "os"

func openPreviewFile(path string) (*os.File, error) {
	return os.Open(path)
}
