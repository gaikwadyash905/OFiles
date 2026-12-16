package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestChmodChangesFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script.sh")
	if err := os.WriteFile(path, []byte("echo ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Chmod(path, 0o751); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o751 {
		t.Fatalf("permissions = %04o, want 0751", info.Mode().Perm())
	}
}

func TestChmodRefusesSymbolicLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows symlink creation requires developer mode or elevated privileges")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Chmod(link, 0o777); err == nil {
		t.Fatal("Chmod followed a symbolic link")
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("target permissions changed to %04o", info.Mode().Perm())
	}
}
