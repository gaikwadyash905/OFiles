//go:build linux

package util

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyToClipboardUsesWaylandHelperWithoutShell(t *testing.T) {
	binDir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "clipboard")
	helper := filepath.Join(binDir, "wl-copy")
	script := "#!/bin/sh\n/bin/cat > \"$OFILES_TEST_CLIPBOARD\"\n"
	if err := os.WriteFile(helper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	t.Setenv("WAYLAND_DISPLAY", "test-wayland")
	t.Setenv("DISPLAY", "")
	t.Setenv("OFILES_TEST_CLIPBOARD", capture)
	value := "path with spaces/$(not-a-command)\n"
	if err := CopyToClipboard(context.Background(), value); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(capture)
	if err != nil || string(got) != value {
		t.Fatalf("clipboard received %q, %v; want exact text %q", got, err, value)
	}
}
