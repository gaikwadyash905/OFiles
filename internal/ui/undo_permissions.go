package ui

import (
	"fmt"
	"os"
	"runtime"

	"github.com/gaikwadyash905/OFiles/internal/fs"
)

func permissionMode(mode os.FileMode) os.FileMode {
	return mode.Perm() | mode&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky)
}

func validPermissionMode(mode os.FileMode) bool {
	return mode == permissionMode(mode)
}

func undoChmodRecord(record undoRecord) error {
	if record.Path == "" || len(record.Identities) != 1 || !record.Identities[0].Strong {
		return fmt.Errorf("permission undo history entry is incomplete")
	}
	info, err := os.Lstat(record.Path)
	if err != nil {
		return fmt.Errorf("inspect %q before permission undo: %w", record.Path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing to change permissions through symbolic link %q", record.Path)
	}
	identity, err := identityForPath(record.Path, info)
	if err != nil || !record.Identities[0].matches(identity) {
		return fmt.Errorf("refusing to undo permissions: %q is no longer the same file", record.Path)
	}
	current := permissionMode(info.Mode())
	if runtime.GOOS == "windows" {
		if current.Perm()&0o200 != record.AppliedMode.Perm()&0o200 {
			return fmt.Errorf("refusing to undo permissions: read-only state of %q changed afterward", record.Path)
		}
	} else if current != record.AppliedMode {
		return fmt.Errorf("refusing to undo permissions: mode of %q changed afterward", record.Path)
	}
	if err := fs.Chmod(record.Path, record.PreviousMode); err != nil {
		return err
	}
	return nil
}
