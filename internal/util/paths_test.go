package util

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePath(t *testing.T) {
	homeDir, _ := os.UserHomeDir()

	tests := []struct {
		name    string
		path    string
		cwd     string
		want    string
		wantErr bool
	}{
		{
			name:    "Absolute path",
			path:    "/tmp/file.txt",
			cwd:     "/tmp/test",
			want:    "/tmp/file.txt",
			wantErr: false,
		},
		{
			name:    "Relative path",
			path:    "file.txt",
			cwd:     "/tmp/test",
			want:    "/tmp/test/file.txt",
			wantErr: false,
		},
		{
			name:    "Relative path with subdir",
			path:    "subdir/file.txt",
			cwd:     "/tmp/test",
			want:    "/tmp/test/subdir/file.txt",
			wantErr: false,
		},
		{
			name:    "Tilde expansion",
			path:    "~/file.txt",
			cwd:     "/tmp/test",
			want:    filepath.Join(homeDir, "file.txt"),
			wantErr: false,
		},
		{
			name:    "Parent directory",
			path:    "../file.txt",
			cwd:     "/tmp/test",
			want:    "/tmp/file.txt",
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolvePath(tt.path, tt.cwd)
			if (err != nil) != tt.wantErr {
				t.Errorf("ResolvePath() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("ResolvePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveMultiplePaths(t *testing.T) {
	tests := []struct {
		name    string
		paths   []string
		cwd     string
		want    []string
		wantErr bool
	}{
		{
			name:    "Multiple relative paths",
			paths:   []string{"file1.txt", "file2.txt"},
			cwd:     "/tmp/test",
			want:    []string{"/tmp/test/file1.txt", "/tmp/test/file2.txt"},
			wantErr: false,
		},
		{
			name:    "Mixed absolute and relative",
			paths:   []string{"/absolute/file.txt", "relative/file.txt"},
			cwd:     "/tmp/test",
			want:    []string{"/absolute/file.txt", "/tmp/test/relative/file.txt"},
			wantErr: false,
		},
		{
			name:    "Empty list",
			paths:   []string{},
			cwd:     "/tmp/test",
			want:    []string{},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveMultiplePaths(tt.paths, tt.cwd)
			if (err != nil) != tt.wantErr {
				t.Errorf("ResolveMultiplePaths() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if len(got) != len(tt.want) {
				t.Errorf("ResolveMultiplePaths() len = %d, want %d", len(got), len(tt.want))
				return
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("ResolveMultiplePaths()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestResolvePathRejectsSymlinkLoop(t *testing.T) {
	root := t.TempDir()
	loop := filepath.Join(root, "loop")
	if err := os.Symlink(loop, loop); err != nil {
		t.Fatalf("create symlink loop: %v", err)
	}

	_, err := ResolvePath(loop, root)
	if err == nil {
		t.Fatalf("expected symlink loop error, got nil")
	}
	if !errors.Is(err, ErrSymlinkLoop) {
		t.Fatalf("expected ErrSymlinkLoop, got %v", err)
	}
}
