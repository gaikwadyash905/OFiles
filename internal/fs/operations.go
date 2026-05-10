package fs

// Backwards-compatible wrappers for callers that still use the legacy API.

func Copy(src, dst string) error {
	_, err := CopyWithOptions(src, dst, DefaultCopyOptions())
	return err
}

func CopyDir(src, dst string) error {
	_, err := CopyDirWithOptions(src, dst, DefaultCopyOptions())
	return err
}

func Move(src, dst string) error {
	_, err := MoveWithOptions(src, dst, DefaultCopyOptions())
	return err
}
