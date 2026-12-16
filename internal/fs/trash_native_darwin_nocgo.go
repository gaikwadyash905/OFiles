//go:build darwin && !cgo

package fs

import "errors"

const nativeTrashEnabled = false

func nativeTrashItem(string) (string, error) {
	return "", errors.New("native macOS Trash requires cgo")
}

func nativeTrashDirectory(string) (string, error) {
	return "", errors.New("native macOS Trash requires cgo")
}
