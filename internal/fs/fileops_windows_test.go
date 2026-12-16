//go:build windows

package fs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDirectoryCollisionRecognizesWindowsExistErrors(t *testing.T) {
	for _, err := range []error{windows.ERROR_ALREADY_EXISTS, windows.ERROR_FILE_EXISTS} {
		if !isDirectoryCollision(err) {
			t.Errorf("isDirectoryCollision(%v) = false, want true", err)
		}
	}
}

func TestWindowsMoveAccessDeniedMergesOnlyDirectoryTargets(t *testing.T) {
	for _, target := range []string{"directory", "file", "missing"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			source, destination := filepath.Join(root, "source"), filepath.Join(root, "destination")
			if err := os.Mkdir(source, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "new.txt"), []byte("incoming"), 0o600); err != nil {
				t.Fatal(err)
			}
			switch target {
			case "directory":
				if err := os.Mkdir(destination, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(destination, "keep.txt"), []byte("existing"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "file":
				if err := os.WriteFile(destination, []byte("existing"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			originalRename, originalNoReplace := renameFile, renameFileNoReplace
			t.Cleanup(func() { renameFile, renameFileNoReplace = originalRename, originalNoReplace })
			deny := func(string, string) error { return windows.ERROR_ACCESS_DENIED }
			renameFile, renameFileNoReplace = deny, deny
			outcome, err := MoveWithOptions(source, destination, DefaultCopyOptions())
			if target == "directory" {
				if err != nil || outcome.Skipped || outcome.CrossDeviceFallback {
					t.Fatalf("directory merge outcome=%+v, error=%v", outcome, err)
				}
				for name, want := range map[string]string{"new.txt": "incoming", "keep.txt": "existing"} {
					if got, err := os.ReadFile(filepath.Join(destination, name)); err != nil || string(got) != want {
						t.Fatalf("merged %s=%q, error=%v; want %q", name, got, err, want)
					}
				}
				if _, err := os.Lstat(source); !os.IsNotExist(err) {
					t.Fatalf("source remained after a completed merge: %v", err)
				}
				return
			}
			if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				t.Fatalf("%s target lost the permission error: %v", target, err)
			}
			if got, err := os.ReadFile(filepath.Join(source, "new.txt")); err != nil || string(got) != "incoming" {
				t.Fatalf("failed move changed its source: %q, %v", got, err)
			}
			if target == "file" {
				if got, err := os.ReadFile(destination); err != nil || string(got) != "existing" {
					t.Fatalf("failed move changed the destination file: %q, %v", got, err)
				}
			} else if _, err := os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatalf("failed move created its destination: %v", err)
			}
		})
	}
}
