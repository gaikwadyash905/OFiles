package fs

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCopySourceRejectsReplacedPath(t *testing.T) {
	dir := t.TempDir()
	expectedPath := filepath.Join(dir, "expected.txt")
	actualPath := filepath.Join(dir, "actual.txt")
	if err := os.WriteFile(expectedPath, []byte("expected"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(actualPath, []byte("unexpected"), 0o600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(expectedPath)
	if err != nil {
		t.Fatal(err)
	}

	source, err := openCopySource(actualPath, expected)
	if err == nil {
		_ = source.Close()
		t.Fatal("openCopySource accepted a different file")
	}
	if err := os.Remove(actualPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(expectedPath, actualPath); err == nil {
		source, openErr := openCopySource(actualPath, expected)
		if openErr == nil {
			_ = source.Close()
			t.Fatal("openCopySource accepted a symlink substituted for the source")
		}
	}
}

func TestCopyDoesNotPublishWhenSourceChangesMidTransfer(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.bin")
	dst := filepath.Join(dir, "destination.bin")
	if err := os.WriteFile(src, bytes.Repeat([]byte("a"), 128*1024), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := false
	opts := DefaultCopyOptions()
	opts.BufferSize = 1024
	opts.Progress = func(int64) {
		if changed {
			return
		}
		changed = true
		if err := os.WriteFile(src, []byte("replacement"), 0o600); err != nil {
			t.Errorf("change source during transfer: %v", err)
		}
	}
	if _, err := CopyWithOptions(src, dst, opts); err == nil {
		t.Fatal("copy succeeded after its source changed")
	}
	if !changed {
		t.Fatal("copy did not invoke progress callback")
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination was published after source changed: %v", err)
	}
}

func TestOpenCopySourceAcceptsOriginalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.txt")
	if err := os.WriteFile(path, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	source, err := openCopySource(path, expected)
	if err != nil {
		t.Fatalf("openCopySource rejected unchanged source: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}
