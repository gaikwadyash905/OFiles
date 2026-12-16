package fs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestCreateFileReportsExistingPathWithoutChangingIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateFile(path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("CreateFile error = %v, want already-exists", err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep" || after.Mode() != before.Mode() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("existing file changed: data=%q mode=%v mtime=%v err=%v", data, after.Mode().Perm(), after.ModTime(), err)
	}
}

func TestCreateFileDoesNotFollowExistingSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := CreateFile(link); !errors.Is(err, os.ErrExist) {
		t.Fatalf("CreateFile symlink error = %v, want already-exists", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "keep" {
		t.Fatalf("symlink target changed: %q, %v", data, err)
	}
}

func TestCreateSymlinkPreservesTargetAndNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	target := filepath.Join("missing", "target.txt")
	if err := CreateSymlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symbolic links are unavailable in this Windows environment: %v", err)
		}
		t.Fatalf("create dangling relative symlink: %v", err)
	}
	got, err := os.Readlink(link)
	if err != nil || got != target {
		t.Fatalf("symlink target = %q, %v; want %q", got, err, target)
	}
	if err := CreateSymlink("replacement", link); !errors.Is(err, os.ErrExist) {
		t.Fatalf("create over existing link error = %v, want already exists", err)
	}
	got, err = os.Readlink(link)
	if err != nil || got != target {
		t.Fatalf("existing symlink changed after collision: %q, %v", got, err)
	}
}

func TestTouchUpdatesExistingFileAndCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := Touch(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.ModTime().After(old) {
		t.Fatalf("touch did not update mtime: info=%v err=%v", info, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatalf("touch changed contents: %q, %v", data, err)
	}
	created := filepath.Join(dir, "nested", "new")
	if err := Touch(created); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(created); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("touch did not create file: info=%v err=%v", info, err)
	}
}
