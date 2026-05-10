package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListDirRefreshesAfterMutation(t *testing.T) {
	dir := t.TempDir()
	firstFile := filepath.Join(dir, "alpha.txt")
	secondFile := filepath.Join(dir, "beta.txt")

	if err := os.WriteFile(firstFile, []byte("a"), 0o644); err != nil {
		t.Fatalf("write first file: %v", err)
	}

	files, err := ListDir(dir)
	if err != nil {
		t.Fatalf("first list: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file before mutation, got %d", len(files))
	}

	if err := os.WriteFile(secondFile, []byte("b"), 0o644); err != nil {
		t.Fatalf("write second file: %v", err)
	}

	InvalidateDirCache(dir)

	files, err = ListDir(dir)
	if err != nil {
		t.Fatalf("second list: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files after mutation, got %d", len(files))
	}
}
