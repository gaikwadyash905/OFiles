package util

import (
	"errors"
	"os"
	"os/user"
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

func TestResolvePathRejectsNULBytes(t *testing.T) {
	for _, tc := range []struct{ path, cwd string }{
		{path: "bad\x00name", cwd: "/tmp"},
		{path: "valid", cwd: "/tmp\x00bad"},
	} {
		if resolved, err := ResolvePath(tc.path, tc.cwd); err == nil {
			t.Errorf("ResolvePath(%q, %q) = %q, want NUL error", tc.path, tc.cwd, resolved)
		}
	}
}

func TestResolvePathTildeUserExpansion(t *testing.T) {
	cwd := t.TempDir()
	current, err := user.Current()
	if err != nil {
		t.Skipf("current user lookup unavailable: %v", err)
	}
	got, err := ResolvePathLexical("~"+current.Username+string(filepath.Separator)+"work", cwd)
	want := filepath.Join(current.HomeDir, "work")
	if err != nil || got != want {
		t.Fatalf("named home expansion = %q, %v; want %q", got, err, want)
	}

	unknown := "~ofiles-user-that-does-not-exist-9d02/work"
	got, err = ResolvePathLexical(unknown, cwd)
	want = filepath.Join(cwd, unknown)
	if err != nil || got != want {
		t.Fatalf("unknown tilde path = %q, %v; want literal %q", got, err, want)
	}
}
