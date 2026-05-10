package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestListDirRejectsSymlinkLoop(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatalf("create symlink loop: %v", err)
	}

	_, err := ListDir(loop)
	if err == nil {
		t.Fatalf("expected symlink loop error, got nil")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "symlink") {
		t.Fatalf("expected symlink-related error, got %v", err)
	}
}

func TestCopyDirRejectsNestedDestination(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(src, "nested")
	if _, err := CopyDirWithOptions(src, dst, DefaultCopyOptions()); err == nil {
		t.Fatalf("expected nested destination error")
	}
}

func TestListDirMemoryGuardrailLargeDirectory(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 4000; i++ {
		path := filepath.Join(dir, "file-"+itoa(i)+".txt")
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatalf("seed file %d: %v", i, err)
		}
	}

	InvalidateDirCache(dir)
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	files, err := ListDir(dir)
	if err != nil {
		t.Fatalf("list dir: %v", err)
	}
	if len(files) != 4000 {
		t.Fatalf("expected 4000 files, got %d", len(files))
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	if allocated > 128*1024*1024 {
		t.Fatalf("memory guardrail exceeded: allocated=%d bytes", allocated)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	buf := [20]byte{}
	idx := len(buf)
	for i > 0 {
		idx--
		buf[idx] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[idx:])
}
