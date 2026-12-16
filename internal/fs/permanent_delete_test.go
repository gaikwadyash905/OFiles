package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFilesystemRootDetection(t *testing.T) {
	root := string(filepath.Separator)
	if volume := filepath.VolumeName(os.TempDir()); volume != "" {
		root = volume + string(filepath.Separator)
	}
	if !isFilesystemRoot(root) {
		t.Fatalf("did not recognize volume root %q", root)
	}
	if isFilesystemRoot(t.TempDir()) {
		t.Fatal("classified an ordinary directory as a filesystem root")
	}
}

func TestPermanentDeleteRejectsEmptyPath(t *testing.T) {
	if err := PermanentDelete(""); err == nil {
		t.Fatal("accepted empty delete path")
	}
}

func TestPermanentDeleteMissingPathIsIdempotent(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "already-gone")
	if err := PermanentDelete(missing); err != nil {
		t.Fatalf("deleting an absent path should be a no-op: %v", err)
	}
}

func TestPermanentDeleteDoesNotFollowDirectorySymlinks(t *testing.T) {
	root := t.TempDir()
	deleteRoot := filepath.Join(root, "to-delete")
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(deleteRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(deleteRoot, "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("directory symlinks are unavailable on this runner: %v", err)
	}

	if err := PermanentDelete(deleteRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(deleteRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("delete root still exists: %v", err)
	}
	if got, err := os.ReadFile(protected); err != nil || string(got) != "keep" {
		t.Fatalf("symlink target was changed: %q, %v", got, err)
	}
}
