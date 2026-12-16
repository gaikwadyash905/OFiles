package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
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

func TestCopyReplacesDestinationSymlink(t *testing.T) {
	dir := t.TempDir()
	src, dst, other := filepath.Join(dir, "src"), filepath.Join(dir, "dst"), filepath.Join(dir, "other")
	for path, content := range map[string]string{src: "new", other: "precious"} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(other, dst); err != nil {
		t.Fatal(err)
	}
	if err := Copy(src, dst); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{dst: "new", other: "precious"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, %v; want %q", path, got, err, want)
		}
	}
	info, err := os.Lstat(dst)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("destination was not replaced: %v", err)
	}
}

func TestCopySymlinkOverwriteInDirectory(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("missing-target", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "link"), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := CopyDir(src, dst); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(filepath.Join(dst, "link"))
	if err != nil || got != "missing-target" {
		t.Fatalf("link = %q, %v", got, err)
	}
}

func TestFailedCopyPreservesDestinationAndCleansStaging(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("precious"), 0644); err != nil {
		t.Fatal(err)
	}
	// A directory can be opened but fails when read, exercising failure after staging.
	if _, err := copyFileContents(dir, dst, info, 4096, nil, nil, true); err == nil {
		t.Fatal("expected read failure")
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "precious" {
		t.Fatalf("destination = %q, %v", got, err)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".ofiles-copy-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("staging left behind: %v, %v", leftovers, err)
	}
}

func TestCopyDirRejectsNestedAliases(t *testing.T) {
	for _, name := range []string{"child", "..hidden"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			src, alias := filepath.Join(root, "src"), filepath.Join(root, "alias")
			if err := os.Mkdir(src, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(src, alias); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(alias, name)
			if _, err := CopyDirWithOptions(src, dst, DefaultCopyOptions()); err == nil {
				t.Fatal("accepted nested destination")
			}
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				t.Fatalf("destination created: %v", err)
			}
		})
	}
}

func TestCopyDirDoesNotFollowChildDestinationSymlink(t *testing.T) {
	root := t.TempDir()
	src, dst, outside := filepath.Join(root, "src"), filepath.Join(root, "dst"), filepath.Join(root, "outside")
	for _, path := range []string{filepath.Join(src, "child"), dst, outside} {
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "child", "file"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "child")); err != nil {
		t.Fatal(err)
	}
	if err := CopyDir(src, dst); err == nil {
		t.Fatal("followed destination symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "file")); !os.IsNotExist(err) {
		t.Fatalf("wrote outside destination: %v", err)
	}
}

func TestCrossDeviceMoveRetainsSourceWhenCopySkips(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	if err := os.WriteFile(src, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	original := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = original })
	renameFileNoReplace = func(_, destination string) error {
		// A destination appears between conflict resolution and the fallback copy.
		if err := os.WriteFile(destination, []byte("keep"), 0644); err != nil {
			return err
		}
		return syscall.EXDEV
	}
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictSkip
	outcome, err := MoveWithOptions(src, dst, opts)
	if err == nil || !outcome.Skipped || !outcome.CrossDeviceFallback {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	for path, want := range map[string]string{src: "source", dst: "keep"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
}

func TestCrossDeviceDirectoryMoveRetainsSkippedChildren(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	for _, path := range []string{src, dst} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{filepath.Join(src, "file"): "source", filepath.Join(dst, "file"): "newer destination"} {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	older, newer := time.Unix(1000, 0), time.Unix(2000, 0)
	for path, stamp := range map[string]time.Time{src: newer, dst: older, filepath.Join(src, "file"): older, filepath.Join(dst, "file"): newer} {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	original := renameFile
	t.Cleanup(func() { renameFile = original })
	renameFile = func(string, string) error { return syscall.EXDEV }
	opts := DefaultCopyOptions()
	opts.ConflictPolicy = ConflictNewer
	outcome, err := MoveWithOptions(src, dst, opts)
	if err == nil || !outcome.Skipped {
		t.Fatalf("outcome %+v, error %v", outcome, err)
	}
	for path, want := range map[string]string{filepath.Join(src, "file"): "source", filepath.Join(dst, "file"): "newer destination"} {
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", path, got, err)
		}
	}
}
