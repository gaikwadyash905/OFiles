//go:build aix || darwin || dragonfly || freebsd || linux || netbsd || openbsd || solaris

package ui

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestReadTextPreviewDoesNotBlockOnFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skipf("cannot create FIFO: %v", err)
	}

	result := make(chan struct {
		text string
		err  error
	}, 1)
	go func() {
		text, err := readTextPreview(path)
		result <- struct {
			text string
			err  error
		}{text, err}
	}()

	select {
	case got := <-result:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.text != "Preview unavailable for this file type" {
			t.Fatalf("FIFO preview = %q", got.text)
		}
	case <-time.After(time.Second):
		_ = os.Remove(path)
		t.Fatal("preview blocked opening a FIFO")
	}
}
