package fs

import (
	"errors"
	"fmt"
	"io"
	stdfs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gaikwadyash905/OFiles/internal/util"
)

type ConflictPolicy string

const (
	ConflictSkip      ConflictPolicy = "skip"
	ConflictOverwrite ConflictPolicy = "overwrite"
	ConflictRename    ConflictPolicy = "rename"
	ConflictNewer     ConflictPolicy = "newer"
)

type CopyOptions struct {
	ConflictPolicy ConflictPolicy
	DryRun         bool
	BufferSize     int
	RetryLimit     int
}

type OperationOutcome struct {
	Source              string
	Destination         string
	ResolvedDestination string
	Skipped             bool
	Renamed             bool
	Overwritten         bool
	DryRun              bool
	CrossDeviceFallback bool
	BytesTransferred    int64
	Reason              string
}

func DefaultCopyOptions() CopyOptions {
	return CopyOptions{
		ConflictPolicy: ConflictOverwrite,
		BufferSize:     256 * 1024,
		RetryLimit:     2,
	}
}

func normalizeCopyOptions(opts CopyOptions) CopyOptions {
	if opts.ConflictPolicy == "" {
		opts.ConflictPolicy = ConflictOverwrite
	}
	if opts.BufferSize <= 0 {
		opts.BufferSize = 256 * 1024
	}
	if opts.RetryLimit < 0 {
		opts.RetryLimit = 0
	}
	return opts
}

var renameFile = os.Rename

func CopyWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := util.EnsureNoSymlinkLoop(src); err != nil {
		return outcome, err
	}
	if err := util.EnsureNoSymlinkLoop(filepath.Dir(dst)); err != nil {
		return outcome, err
	}

	info, err := os.Lstat(src)
	if err != nil {
		return outcome, fmt.Errorf("cannot copy: stat source %q: %w", src, err)
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return outcome, fmt.Errorf("cannot copy: %q is not a regular file or symlink", src)
	}

	resolvedDst, skip, reason, renamed, err := resolveCopyDestination(src, dst, info, opts)
	if err != nil {
		return outcome, err
	}
	outcome.ResolvedDestination = resolvedDst
	outcome.Skipped = skip
	outcome.Renamed = renamed
	outcome.Reason = reason
	if skip || opts.DryRun {
		outcome.DryRun = opts.DryRun
		if opts.DryRun && outcome.Reason == "" {
			outcome.Reason = "dry-run"
		}
		return outcome, nil
	}

	bytesWritten, err := copyFileContents(src, resolvedDst, info, opts.BufferSize)
	if err != nil {
		return outcome, err
	}
	outcome.BytesTransferred = bytesWritten
	if outcome.Renamed {
		outcome.Overwritten = false
	} else if resolvedDst == dst {
		outcome.Overwritten = true
	}
	InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
	return outcome, nil
}

func CopyDirWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := util.EnsureNoSymlinkLoop(src); err != nil {
		return outcome, err
	}
	if err := util.EnsureNoSymlinkLoop(filepath.Dir(dst)); err != nil {
		return outcome, err
	}

	info, err := os.Lstat(src)
	if err != nil {
		return outcome, fmt.Errorf("cannot copy dir: stat %q: %w", src, err)
	}
	if !info.IsDir() {
		return outcome, fmt.Errorf("cannot copy dir: %q is not a directory", src)
	}

	resolvedDst, skip, reason, renamed, err := resolveDirectoryDestination(src, dst, info, opts)
	if err != nil {
		return outcome, err
	}
	outcome.ResolvedDestination = resolvedDst
	outcome.Skipped = skip
	outcome.Renamed = renamed
	outcome.Reason = reason
	if skip || opts.DryRun {
		outcome.DryRun = opts.DryRun
		if opts.DryRun && outcome.Reason == "" {
			outcome.Reason = "dry-run"
		}
		return outcome, nil
	}
	if err := ensureDestinationNotNested(src, resolvedDst); err != nil {
		return outcome, err
	}

	if err := os.MkdirAll(resolvedDst, info.Mode()); err != nil {
		return outcome, fmt.Errorf("cannot copy dir: mkdir %q: %w", resolvedDst, err)
	}

	var bytesTransferred int64
	err = filepath.WalkDir(src, func(path string, d stdfs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("cannot copy dir: walk %q: %w", path, walkErr)
		}
		if path == src {
			return nil
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(resolvedDst, rel)

		if d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode())
		}

		if d.Type()&os.ModeSymlink != 0 {
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("cannot copy symlink %q: %w", path, err)
			}
			if existing, statErr := os.Lstat(target); statErr == nil {
				target, skip, _, _, err = resolveExistingTarget(path, target, existing, opts)
				if err != nil {
					return err
				}
				if skip {
					return nil
				}
			}
			if opts.DryRun {
				return nil
			}
			if err := os.Symlink(linkTarget, target); err != nil {
				return err
			}
			return nil
		}

		copied, err := CopyWithOptions(path, target, opts)
		if err != nil {
			return err
		}
		bytesTransferred += copied.BytesTransferred
		return nil
	})
	if err != nil {
		return outcome, err
	}
	outcome.BytesTransferred = bytesTransferred
	InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
	return outcome, nil
}

func MoveWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := util.EnsureNoSymlinkLoop(src); err != nil {
		return outcome, err
	}
	if err := util.EnsureNoSymlinkLoop(filepath.Dir(dst)); err != nil {
		return outcome, err
	}

	info, err := os.Lstat(src)
	if err != nil {
		return outcome, fmt.Errorf("cannot move %q to %q: stat source: %w", src, dst, err)
	}

	resolvedDst, skip, reason, renamed, err := resolveMoveDestination(src, dst, info, opts)
	if err != nil {
		return outcome, err
	}
	outcome.ResolvedDestination = resolvedDst
	outcome.Skipped = skip
	outcome.Renamed = renamed
	outcome.Reason = reason
	if skip || opts.DryRun {
		outcome.DryRun = opts.DryRun
		if opts.DryRun && outcome.Reason == "" {
			outcome.Reason = "dry-run"
		}
		return outcome, nil
	}
	if info.IsDir() {
		if err := ensureDestinationNotNested(src, resolvedDst); err != nil {
			return outcome, err
		}
	}

	if err := renameFile(src, resolvedDst); err == nil {
		InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
		return outcome, nil
	} else if !isCrossDeviceRenameError(err) {
		return outcome, fmt.Errorf("cannot move %q to %q: %w", src, resolvedDst, err)
	}

	outcome.CrossDeviceFallback = true
	if info.IsDir() {
		copyOutcome, copyErr := CopyDirWithOptions(src, resolvedDst, opts)
		if copyErr != nil {
			return outcome, copyErr
		}
		outcome.BytesTransferred = copyOutcome.BytesTransferred
	} else {
		copyOutcome, copyErr := CopyWithOptions(src, resolvedDst, opts)
		if copyErr != nil {
			return outcome, copyErr
		}
		outcome.BytesTransferred = copyOutcome.BytesTransferred
	}

	if err := os.RemoveAll(src); err != nil {
		return outcome, fmt.Errorf("cannot move %q to %q: remove source after copy fallback: %w", src, resolvedDst, err)
	}
	InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
	return outcome, nil
}

func Rename(src, newName string) error {
	if err := util.EnsureNoSymlinkLoop(src); err != nil {
		return err
	}
	dir := filepath.Dir(src)
	dst := filepath.Join(dir, newName)
	if err := renameFile(src, dst); err != nil {
		return fmt.Errorf("cannot rename %q to %q: %w", src, newName, err)
	}
	InvalidateDirCache(dir)
	return nil
}

func Delete(path string) error {
	if err := util.EnsureNoSymlinkLoop(path); err != nil {
		return err
	}
	if err := Trash(path); err != nil {
		return fmt.Errorf("cannot delete (trash) %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(path))
	return nil
}

func PermanentDelete(path string) error {
	if err := util.EnsureNoSymlinkLoop(path); err != nil {
		return err
	}
	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("cannot permanently delete %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(path))
	return nil
}

func CreateDir(path string) error {
	if path == "" {
		return fmt.Errorf("cannot create dir: empty path")
	}
	if err := util.EnsureNoSymlinkLoop(filepath.Dir(path)); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("cannot create dir %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(path))
	return nil
}

func CreateFile(path string) error {
	if path == "" {
		return fmt.Errorf("cannot create file: empty path")
	}
	trimmed := strings.TrimRight(path, string(filepath.Separator))
	if trimmed == "" {
		return fmt.Errorf("cannot create file: invalid file path %q", path)
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0755); err != nil {
		return fmt.Errorf("cannot create file: mkdir %q: %w", filepath.Dir(trimmed), err)
	}
	if err := util.EnsureNoSymlinkLoop(filepath.Dir(trimmed)); err != nil {
		return err
	}
	f, err := os.OpenFile(trimmed, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return fmt.Errorf("cannot create file %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(trimmed))
	return f.Close()
}

func resolveCopyDestination(src, dst string, srcInfo stdfs.FileInfo, opts CopyOptions) (string, bool, string, bool, error) {
	if existing, err := os.Lstat(dst); err == nil {
		return resolveExistingTarget(src, dst, existing, opts)
	}
	return dst, false, "", false, nil
}

func resolveDirectoryDestination(src, dst string, srcInfo stdfs.FileInfo, opts CopyOptions) (string, bool, string, bool, error) {
	if existing, err := os.Lstat(dst); err == nil {
		if !existing.IsDir() {
			return "", false, "", false, fmt.Errorf("cannot copy dir: destination %q exists and is not a directory", dst)
		}
		return resolveExistingTarget(src, dst, existing, opts)
	}
	return dst, false, "", false, nil
}

func resolveMoveDestination(src, dst string, srcInfo stdfs.FileInfo, opts CopyOptions) (string, bool, string, bool, error) {
	if existing, err := os.Lstat(dst); err == nil {
		return resolveExistingTarget(src, dst, existing, opts)
	}
	return dst, false, "", false, nil
}

func resolveExistingTarget(src, dst string, existing stdfs.FileInfo, opts CopyOptions) (string, bool, string, bool, error) {
	if opts.ConflictPolicy == ConflictSkip {
		return dst, true, "skipped-existing", false, nil
	}

	if opts.ConflictPolicy == ConflictNewer {
		srcInfo, err := os.Lstat(src)
		if err != nil {
			return "", false, "", false, err
		}
		if !srcInfo.ModTime().After(existing.ModTime()) {
			return dst, true, "skipped-not-newer", false, nil
		}
		return dst, false, "newer-overwrite", false, nil
	}

	if opts.ConflictPolicy == ConflictRename {
		resolved := uniqueSiblingPath(dst)
		return resolved, false, "renamed-to-avoid-conflict", true, nil
	}

	return dst, false, "overwrite", false, nil
}

func uniqueSiblingPath(path string) string {
	dir := filepath.Dir(path)
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(filepath.Base(path), ext)
	for i := 1; i < 10000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", base, i, ext))
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", base, time.Now().UnixNano(), ext))
}

func ensureDestinationNotNested(src, dst string) error {
	cleanSrc := filepath.Clean(src)
	cleanDst := filepath.Clean(dst)
	if cleanSrc == cleanDst {
		return fmt.Errorf("cannot copy dir: destination %q equals source %q", dst, src)
	}
	rel, err := filepath.Rel(cleanSrc, cleanDst)
	if err != nil {
		return nil
	}
	if rel == "." || (!strings.HasPrefix(rel, "..") && rel != "") {
		return fmt.Errorf("cannot copy dir: destination %q is inside source %q", dst, src)
	}
	return nil
}

func copyFileContents(src, dst string, srcInfo stdfs.FileInfo, bufferSize int) (int64, error) {
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		linkTarget, err := os.Readlink(src)
		if err != nil {
			return 0, fmt.Errorf("cannot copy symlink %q: %w", src, err)
		}
		if err := os.Symlink(linkTarget, dst); err != nil {
			return 0, fmt.Errorf("cannot copy symlink %q: %w", src, err)
		}
		return 0, nil
	}

	if dstInfo, err := os.Lstat(dst); err == nil && os.SameFile(srcInfo, dstInfo) {
		return 0, nil
	}

	source, err := os.Open(src)
	if err != nil {
		return 0, fmt.Errorf("cannot copy: open source %q: %w", src, err)
	}
	defer source.Close()

	destination, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, srcInfo.Mode())
	if err != nil {
		return 0, fmt.Errorf("cannot copy: open destination %q: %w", dst, err)
	}
	defer destination.Close()

	buf := make([]byte, bufferSize)
	var written int64
	for {
		n, readErr := source.Read(buf)
		if n > 0 {
			if _, err := destination.Write(buf[:n]); err != nil {
				return written, fmt.Errorf("cannot copy: write to %q: %w", dst, err)
			}
			written += int64(n)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, fmt.Errorf("cannot copy: read from %q: %w", src, readErr)
		}
	}
	if err := destination.Sync(); err != nil {
		return written, fmt.Errorf("cannot copy: sync %q: %w", dst, err)
	}
	return written, nil
}

func isCrossDeviceRenameError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EXDEV) {
		return true
	}
	var linkErr *os.LinkError
	if errors.As(err, &linkErr) {
		return errors.Is(linkErr.Err, syscall.EXDEV)
	}
	return strings.Contains(strings.ToLower(err.Error()), "cross-device link")
}
