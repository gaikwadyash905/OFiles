package ui

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/models"
)

func TestReadZipArchivePreviewListsEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "project.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range map[string]string{"src/": "", "src/main.go": "package main"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	preview, err := readArchivePreview(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Archive: project.zip", "Entries: 2", "src/", "src/main.go"} {
		if !strings.Contains(preview, want) {
			t.Errorf("archive preview missing %q: %q", want, preview)
		}
	}
}

func TestReadCompressedTarArchivePreviewListsEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source.tar.gz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	archive := tar.NewWriter(gz)
	content := []byte("package source")
	if err := archive.WriteHeader(&tar.Header{Name: "src/main.go", Mode: 0o644, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	preview, err := readArchivePreview(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Archive: source.tar.gz", "Entries: 1", "src/main.go"} {
		if !strings.Contains(preview, want) {
			t.Errorf("archive preview missing %q: %q", want, preview)
		}
	}
}

func TestArchivePreviewIsReadOnlyBoundedAndRecognizesFormats(t *testing.T) {
	for _, name := range []string{"x.zip", "x.tar", "x.tar.gz", "x.tgz", "X.ZIP"} {
		if !supportsArchivePreview(name) {
			t.Errorf("supported archive %q was not recognized", name)
		}
	}
	for _, name := range []string{"x.gz", "x.7z", "x.rar"} {
		if supportsArchivePreview(name) {
			t.Errorf("unsupported archive %q was recognized", name)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if msg := archivePreviewCmd(ctx, "missing.zip", 4)(); msg != nil {
		t.Fatalf("canceled archive preview returned a message: %#v", msg)
	}

	path := filepath.Join(t.TempDir(), "many.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for i := 0; i <= archivePreviewEntryLimit; i++ {
		entry, err := writer.Create(fmt.Sprintf("entry-%03d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	preview, err := readArchivePreview(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview, "preview limit reached") || strings.Contains(preview, "entry-300.txt") {
		t.Fatalf("archive entry limit was not applied: tail=%q", preview[len(preview)-80:])
	}
	if len(preview) > archivePreviewByteLimit {
		t.Fatalf("archive preview used %d bytes, limit is %d", len(preview), archivePreviewByteLimit)
	}
}

func TestZipPreviewRejectsNonFilesAndOversizedArchives(t *testing.T) {
	dir := t.TempDir()
	if _, err := readZipPreview(dir); err == nil {
		t.Fatal("directory was accepted as a ZIP archive")
	}
	path := filepath.Join(dir, "oversized.zip")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, archivePreviewZipLimit+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readZipPreview(path); err == nil || !strings.Contains(err.Error(), "preview limit") {
		t.Fatalf("oversized ZIP error = %v, want preview-limit error", err)
	}
}

func TestFormatArchiveEntrySizeHandlesUnsignedOverflow(t *testing.T) {
	if got := formatArchiveEntrySize(uint64(1 << 63)); got != ">8 EiB" {
		t.Fatalf("oversized ZIP entry size = %q, want >8 EiB", got)
	}
	if got := formatArchiveEntrySize(0); got != "0 B" {
		t.Fatalf("empty ZIP entry size = %q, want 0 B", got)
	}
}

func TestSelectedArchiveUsesBuiltInPreview(t *testing.T) {
	app, root := createTestApp(t)
	app.extensions = nil
	app.state.ShowPreview = true
	app.state.ShowPreviewText = true
	app.state.Files = []models.FileInfo{{Name: "sample.zip"}}
	app.state.Cursor = 0
	path := filepath.Join(root, "sample.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	entry, err := writer.Create("README.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	cmd := app.updatePreview(context.Background(), 42)
	if cmd == nil {
		t.Fatal("archive selection produced no preview command")
	}
	result := cmd()
	batch, ok := result.(tea.BatchMsg)
	if !ok {
		t.Fatalf("preview update returned %T, want a batch", result)
	}
	for _, subcommand := range batch {
		if msg, ok := subcommand().(TextPreviewMsg); ok {
			if msg.Token != 42 || !strings.Contains(msg.Text, "README.md") {
				t.Fatalf("archive preview message = %+v", msg)
			}
			return
		}
	}
	t.Fatal("archive selection did not schedule the built-in archive preview")
}
