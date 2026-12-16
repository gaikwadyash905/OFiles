//go:build !darwin

package fs

func moveToSystemTrash(string) (TrashEntry, bool, error) {
	return TrashEntry{}, false, nil
}

func systemTrashDirectory() (string, bool, error) {
	return "", false, nil
}
