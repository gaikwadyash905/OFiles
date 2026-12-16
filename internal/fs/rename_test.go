package fs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRenameNeverOverwrites(t *testing.T) {
	for _, symlink := range []bool{false, true} {
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "existing")
		if err := os.WriteFile(src, []byte("source"), 0644); err != nil {
			t.Fatal(err)
		}
		if symlink {
			if err := os.Symlink("missing", dst); err != nil {
				t.Logf("skipping symlink collision case: %v", err)
				continue
			}
		} else {
			if err := os.WriteFile(dst, []byte("keep"), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := Rename(src, "existing"); err == nil {
			t.Fatal("accepted collision")
		}
		if got, err := os.ReadFile(src); err != nil || string(got) != "source" {
			t.Fatal("source changed")
		}
		if symlink {
			if got, err := os.Readlink(dst); err != nil || got != "missing" {
				t.Fatal("symlink changed")
			}
		} else {
			if got, err := os.ReadFile(dst); err != nil || string(got) != "keep" {
				t.Fatal("destination changed")
			}
		}
	}
}

func TestRenameValidatesName(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source")
	if err := os.WriteFile(src, []byte("content"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", ".", "..", "../escape", "nested/file", "/absolute"} {
		if err := Rename(src, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if err := Rename(src, " café "); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, " café ")); err != nil || string(got) != "content" {
		t.Fatalf("renamed content %q, %v", got, err)
	}
}
