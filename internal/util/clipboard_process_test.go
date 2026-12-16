package util

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const clipboardProcessCaptureEnv = "OFILES_TEST_CLIPBOARD_PROCESS_CAPTURE"

// init turns a copy of the test executable into a harmless clipboard helper.
// This lets native CI exercise real helper lookup and stdin delivery without
// touching a user's desktop clipboard.
func init() {
	capture := os.Getenv(clipboardProcessCaptureEnv)
	if capture == "" {
		return
	}
	file, err := os.Create(capture)
	if err == nil {
		_, err = io.Copy(file, os.Stdin)
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestCopyToClipboardRunsNativeHelperProcess(t *testing.T) {
	helperName := "wl-copy"
	switch runtime.GOOS {
	case "darwin":
		helperName = "pbcopy"
	case "windows":
		helperName = "clip.exe"
	case "linux":
		t.Setenv("WAYLAND_DISPLAY", "ofiles-test-wayland")
		t.Setenv("DISPLAY", "")
	default:
		t.Skipf("no clipboard helper configured for %s", runtime.GOOS)
	}

	binDir := t.TempDir()
	helperPath := filepath.Join(binDir, helperName)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperPath, data, 0o700); err != nil {
		t.Fatal(err)
	}

	capture := filepath.Join(t.TempDir(), "clipboard capture")
	t.Setenv(clipboardProcessCaptureEnv, capture)
	pathList := binDir
	if current := os.Getenv("PATH"); current != "" {
		pathList += string(os.PathListSeparator) + current
	}
	t.Setenv("PATH", pathList)

	value := "/tmp/a b/$(must-not-run)\n世界\n"
	if err := CopyToClipboard(t.Context(), value); err != nil {
		t.Fatalf("CopyToClipboard: %v", err)
	}
	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != value {
		t.Fatalf("native helper received %q, want exact payload %q", got, value)
	}
}
