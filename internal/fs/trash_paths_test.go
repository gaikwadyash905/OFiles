package fs

import (
	"path/filepath"
	"testing"
)

func TestTrashBaseDirectoryUsesPlatformDataLocations(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home", "tester")
	local := filepath.Join(t.TempDir(), "profiles", "tester", "local")
	tests := []struct {
		name         string
		goos         string
		xdgDataHome  string
		localAppData string
		want         string
	}{
		{
			name: "linux default",
			goos: "linux",
			want: filepath.Join(home, ".local", "share", "Trash"),
		},
		{
			name:        "linux XDG override",
			goos:        "linux",
			xdgDataHome: filepath.Join(home, "data"),
			want:        filepath.Join(home, "data", "Trash"),
		},
		{
			name: "macOS application support",
			goos: "darwin",
			want: filepath.Join(home, "Library", "Application Support", "OFiles", "Trash"),
		},
		{
			name:         "Windows local app data",
			goos:         "windows",
			localAppData: local,
			want:         filepath.Join(local, "OFiles", "Trash"),
		},
		{
			name: "Windows fallback",
			goos: "windows",
			want: filepath.Join(home, "AppData", "Local", "OFiles", "Trash"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trashBaseDirectory(tt.goos, home, tt.xdgDataHome, tt.localAppData); got != tt.want {
				t.Fatalf("trashBaseDirectory() = %q, want %q", got, tt.want)
			}
		})
	}
}
