package fs

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCanceledCopyPreservesExistingDestination(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("new data"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("keep this"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opts := DefaultCopyOptions()
	opts.Context = ctx
	if _, err := CopyWithOptions(src, dst, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "keep this" {
		t.Fatalf("destination changed: %q, %v", got, err)
	}
	staging, err := filepath.Glob(filepath.Join(dir, ".ofiles-copy-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("staging remains: %v, %v", staging, err)
	}
}

func TestCanceledMoveKeepsSource(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	if err := os.WriteFile(src, []byte("source"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	opts := DefaultCopyOptions()
	opts.Context = ctx
	if _, err := MoveWithOptions(src, dst, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("move error = %v", err)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != "source" {
		t.Fatalf("source changed: %q, %v", got, err)
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination created: %v", err)
	}
}

func TestMidTransferCancellationDoesNotPublishPartialFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	contents := make([]byte, 2*1024*1024)
	for i := range contents {
		contents[i] = byte(i)
	}
	if err := os.WriteFile(src, contents, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := DefaultCopyOptions()
	opts.Context = ctx
	var transferred int64
	opts.Progress = func(delta int64) {
		transferred += delta
		cancel()
	}
	if _, err := CopyWithOptions(src, dst, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("copy error = %v, want cancellation", err)
	}
	if transferred == 0 {
		t.Fatal("test canceled before any bytes were transferred")
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial destination was published: %v", err)
	}
	staging, err := filepath.Glob(filepath.Join(dir, ".ofiles-copy-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("copy staging remains after cancellation: %v, %v", staging, err)
	}
}

func TestMidTransferCrossDeviceMoveCancellationKeepsSource(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "destination")
	contents := make([]byte, 2*1024*1024)
	for i := range contents {
		contents[i] = byte(i * 7)
	}
	if err := os.WriteFile(src, contents, 0o644); err != nil {
		t.Fatal(err)
	}
	originalRename := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = originalRename })
	renameFileNoReplace = func(string, string) error { return syscall.EXDEV }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := DefaultCopyOptions()
	opts.Context = ctx
	var transferred int64
	opts.Progress = func(delta int64) {
		transferred += delta
		cancel()
	}
	if _, err := MoveWithOptions(src, dst, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("move error = %v, want cancellation", err)
	}
	if transferred == 0 {
		t.Fatal("test canceled before any bytes were transferred")
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, contents) {
		t.Fatalf("source changed after canceled move: bytes=%d err=%v", len(got), err)
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial move destination was published: %v", err)
	}
	staging, err := filepath.Glob(filepath.Join(dir, ".ofiles-copy-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("copy staging remains after cancellation: %v, %v", staging, err)
	}
}

func TestCanceledCrossDeviceDirectoryMoveDoesNotPublishPartialTree(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source-tree"), filepath.Join(dir, "destination-tree")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	contents := make([]byte, 2*1024*1024)
	for i := range contents {
		contents[i] = byte(i * 13)
	}
	for _, name := range []string{"one.bin", "two.bin"} {
		if err := os.WriteFile(filepath.Join(src, name), contents, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	originalRename := renameFileNoReplace
	t.Cleanup(func() { renameFileNoReplace = originalRename })
	renameFileNoReplace = func(string, string) error { return syscall.EXDEV }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opts := DefaultCopyOptions()
	opts.Context = ctx
	var transferred int64
	opts.Progress = func(delta int64) {
		transferred += delta
		cancel()
	}
	if _, err := MoveWithOptions(src, dst, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("directory move error = %v, want cancellation", err)
	}
	if transferred == 0 {
		t.Fatal("test canceled before any bytes were transferred")
	}
	for _, name := range []string{"one.bin", "two.bin"} {
		got, err := os.ReadFile(filepath.Join(src, name))
		if err != nil || !bytes.Equal(got, contents) {
			t.Fatalf("source item %q changed: bytes=%d err=%v", name, len(got), err)
		}
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial destination tree was published: %v", err)
	}
	for _, pattern := range []string{".ofiles-copy-*", ".ofiles-copy-dir-*"} {
		staging, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil || len(staging) != 0 {
			t.Fatalf("staging remains after cancellation (%s): %v, %v", pattern, staging, err)
		}
	}
}
