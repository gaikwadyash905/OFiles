package fs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	stdfs "io/fs"
	"os"
	"path/filepath"
	"runtime"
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

const maxLateRenameCollisions = 32

type CopyOptions struct {
	Context        context.Context
	Progress       func(int64)
	ConflictPolicy ConflictPolicy
	DryRun         bool
	BufferSize     int
	RetryLimit     int
}

type OperationOutcome struct {
	Source              string `json:"source"`
	Destination         string `json:"destination"`
	ResolvedDestination string `json:"resolved_destination"`
	Skipped             bool   `json:"skipped"`
	Renamed             bool   `json:"renamed"`
	Overwritten         bool   `json:"overwritten"`
	CreatedDestination  bool   `json:"created_destination"`
	DryRun              bool   `json:"dry_run"`
	CrossDeviceFallback bool   `json:"cross_device_fallback"`
	BytesTransferred    int64  `json:"bytes_transferred"`
	Reason              string `json:"reason"`
}

func DefaultCopyOptions() CopyOptions {
	return CopyOptions{
		ConflictPolicy: ConflictOverwrite,
		BufferSize:     256 * 1024,
		RetryLimit:     2,
	}
}

func normalizeCopyOptions(opts CopyOptions) CopyOptions {
	if opts.Context == nil {
		opts.Context = context.Background()
	}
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

func ValidateConflictPolicy(policy ConflictPolicy) error {
	switch policy {
	case ConflictSkip, ConflictOverwrite, ConflictRename, ConflictNewer:
		return nil
	default:
		return fmt.Errorf("invalid conflict policy %q (use skip, overwrite, rename, or newer)", policy)
	}
}

var renameFile = os.Rename
var renameFileNoReplace = renameNoReplace
var publishNoReplace = renameNoReplace

var errCopySameFile = errors.New("source and destination are the same file")

func isOverwriteReason(reason string) bool {
	return reason == "overwrite" || reason == "newer-overwrite"
}

func CopyWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := ValidateConflictPolicy(opts.ConflictPolicy); err != nil {
		return outcome, err
	}
	if err := opts.Context.Err(); err != nil {
		return outcome, err
	}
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
	if dstInfo, err := os.Lstat(resolvedDst); err == nil && os.SameFile(info, dstInfo) {
		outcome.Skipped = true
		outcome.Reason = "same-file"
		return outcome, nil
	}

	var bytesWritten int64
	for collisions := 0; ; collisions++ {
		bytesWritten, err = copyFileContents(src, resolvedDst, info, opts.BufferSize, opts.Context, opts.Progress, isOverwriteReason(reason))
		if errors.Is(err, errCopySameFile) {
			outcome.Skipped = true
			outcome.Reason = "same-file"
			return outcome, nil
		}
		if err == nil {
			break
		}
		if opts.ConflictPolicy != ConflictRename || !errors.Is(err, os.ErrExist) || collisions >= maxLateRenameCollisions {
			return outcome, err
		}
		resolvedDst, skip, reason, renamed, err = resolveCopyDestination(src, dst, info, opts)
		if err != nil {
			return outcome, err
		}
		if skip {
			outcome.Skipped = true
			outcome.Reason = reason
			return outcome, nil
		}
		outcome.ResolvedDestination = resolvedDst
		outcome.Renamed = outcome.Renamed || renamed
		outcome.Reason = reason
	}
	outcome.BytesTransferred = bytesWritten
	outcome.Overwritten = isOverwriteReason(reason)
	outcome.CreatedDestination = !outcome.Overwritten
	InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
	return outcome, nil
}

func CopyDirWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := ValidateConflictPolicy(opts.ConflictPolicy); err != nil {
		return outcome, err
	}
	if err := opts.Context.Err(); err != nil {
		return outcome, err
	}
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

	if _, err := os.Lstat(resolvedDst); errors.Is(err, os.ErrNotExist) {
		return copyDirectoryAtomically(src, dst, resolvedDst, info, opts, outcome)
	}
	allowExistingRoot := isOverwriteReason(reason) || opts.ConflictPolicy == ConflictNewer
	return copyDirectoryContents(src, resolvedDst, info, opts, outcome, allowExistingRoot, true)
}

func copyDirectoryAtomically(src, requestedDst, resolvedDst string, info stdfs.FileInfo, opts CopyOptions, outcome OperationOutcome) (OperationOutcome, error) {
	parent := filepath.Dir(resolvedDst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return outcome, fmt.Errorf("cannot copy dir: mkdir %q: %w", parent, err)
	}
	staging, err := os.MkdirTemp(parent, ".ofiles-copy-dir-*")
	if err != nil {
		return outcome, fmt.Errorf("cannot copy dir: stage %q: %w", resolvedDst, err)
	}
	defer os.RemoveAll(staging)

	stagedOutcome, err := copyDirectoryContents(src, staging, info, opts, outcome, true, false)
	outcome.Skipped = stagedOutcome.Skipped
	outcome.Renamed = stagedOutcome.Renamed
	outcome.Overwritten = stagedOutcome.Overwritten
	outcome.BytesTransferred = stagedOutcome.BytesTransferred
	if err != nil {
		return outcome, err
	}

	for collisions := 0; ; collisions++ {
		if err := opts.Context.Err(); err != nil {
			return outcome, err
		}
		if err := renameFileNoReplace(staging, resolvedDst); err == nil {
			outcome.ResolvedDestination = resolvedDst
			outcome.CreatedDestination = true
			InvalidateDirCache(filepath.Dir(src), parent, resolvedDst)
			return outcome, nil
		} else if errors.Is(err, os.ErrExist) {
			switch opts.ConflictPolicy {
			case ConflictRename:
				if collisions >= maxLateRenameCollisions {
					return outcome, fmt.Errorf("cannot copy dir: too many late destination collisions for %q", requestedDst)
				}
				var skip, renamed bool
				var reason string
				resolvedDst, skip, reason, renamed, err = resolveDirectoryDestination(src, requestedDst, info, opts)
				if err != nil {
					return outcome, err
				}
				if skip {
					outcome.Skipped = true
					outcome.Reason = reason
					return outcome, nil
				}
				outcome.ResolvedDestination = resolvedDst
				outcome.Renamed = outcome.Renamed || renamed
				outcome.Reason = reason
				continue
			case ConflictSkip:
				outcome.Skipped = true
				outcome.Reason = "skipped-existing"
				return outcome, nil
			case ConflictNewer:
				var skip, renamed bool
				var reason string
				resolvedDst, skip, reason, renamed, err = resolveDirectoryDestination(src, requestedDst, info, opts)
				if err != nil {
					return outcome, err
				}
				if skip {
					outcome.Skipped = true
					outcome.Reason = reason
					return outcome, nil
				}
				// The destination appeared while staging. Merge under the configured
				// newer policy rather than replacing an unrelated directory.
				outcome.ResolvedDestination = resolvedDst
				outcome.Renamed = outcome.Renamed || renamed
				outcome.Reason = reason
				return copyDirectoryContents(src, resolvedDst, info, opts, outcome, true, true)
			default:
				return outcome, fmt.Errorf("cannot copy dir: destination %q appeared during copy: %w", resolvedDst, err)
			}
		} else {
			return outcome, fmt.Errorf("cannot copy dir: publish %q: %w", resolvedDst, err)
		}
	}
}

func copyDirectoryContents(src, resolvedDst string, info stdfs.FileInfo, opts CopyOptions, outcome OperationOutcome, allowExistingRoot, preserveExistingMetadata bool) (OperationOutcome, error) {
	_, rootStatErr := os.Lstat(resolvedDst)
	rootCreated := errors.Is(rootStatErr, os.ErrNotExist) || !preserveExistingMetadata
	if err := prepareCopyDirectory(resolvedDst, info.Mode(), allowExistingRoot, preserveExistingMetadata); err != nil {
		return outcome, fmt.Errorf("cannot copy dir: mkdir %q: %w", resolvedDst, err)
	}
	directories := []directoryMetadata{{path: resolvedDst, info: info, copyMetadata: rootCreated}}
	defer func() {
		paths := []string{filepath.Dir(src), filepath.Dir(resolvedDst), resolvedDst}
		for _, directory := range directories {
			paths = append(paths, directory.path)
		}
		InvalidateDirCache(paths...)
	}()

	var bytesTransferred int64
	err := filepath.WalkDir(src, func(path string, d stdfs.DirEntry, walkErr error) error {
		if err := opts.Context.Err(); err != nil {
			return err
		}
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
			_, targetStatErr := os.Lstat(target)
			created := errors.Is(targetStatErr, os.ErrNotExist) || !preserveExistingMetadata
			if err := prepareCopyDirectory(target, info.Mode(), true, preserveExistingMetadata); err != nil {
				return err
			}
			directories = append(directories, directoryMetadata{path: target, info: info, copyMetadata: created})
			return nil
		}

		copied, err := CopyWithOptions(path, target, opts)
		if err != nil {
			return err
		}
		outcome.Skipped = outcome.Skipped || copied.Skipped
		outcome.Renamed = outcome.Renamed || copied.Renamed
		outcome.Overwritten = outcome.Overwritten || copied.Overwritten
		bytesTransferred += copied.BytesTransferred
		return nil
	})
	if err != nil {
		return outcome, err
	}
	// Apply directory metadata bottom-up so restrictive permissions and source
	// mtimes don't interfere with creating or populating children.
	for i := len(directories) - 1; i >= 0; i-- {
		if directories[i].copyMetadata {
			if err := applyCopiedMetadata(directories[i].path, directories[i].info); err != nil {
				return outcome, fmt.Errorf("cannot copy dir: preserve metadata for %q: %w", directories[i].path, err)
			}
		}
	}
	outcome.BytesTransferred = bytesTransferred
	return outcome, nil
}

type directoryMetadata struct {
	path         string
	info         stdfs.FileInfo
	copyMetadata bool
}

func applyCopiedMetadata(path string, info stdfs.FileInfo) error {
	// Apply timestamps before permissions: on Windows, setting the read-only
	// attribute can prevent the later timestamp update.
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	return os.Chmod(path, info.Mode())
}

func MoveWithOptions(src, dst string, opts CopyOptions) (OperationOutcome, error) {
	opts = normalizeCopyOptions(opts)
	outcome := OperationOutcome{Source: src, Destination: dst}
	if err := ValidateConflictPolicy(opts.ConflictPolicy); err != nil {
		return outcome, err
	}
	if err := opts.Context.Err(); err != nil {
		return outcome, err
	}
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
	if dstInfo, err := os.Lstat(resolvedDst); err == nil && os.SameFile(info, dstInfo) {
		outcome.Skipped = true
		outcome.Reason = "same-file"
		return outcome, nil
	}
	if info.IsDir() {
		if err := ensureDestinationNotNested(src, resolvedDst); err != nil {
			return outcome, err
		}
	}

	if err := opts.Context.Err(); err != nil {
		return outcome, err
	}
	rename := renameFileNoReplace
	if isOverwriteReason(reason) {
		rename = renameFile
	}
	err = rename(src, resolvedDst)
	for collisions := 0; errors.Is(err, os.ErrExist) && opts.ConflictPolicy == ConflictRename && collisions < maxLateRenameCollisions; collisions++ {
		resolvedDst, skip, reason, renamed, err = resolveMoveDestination(src, dst, info, opts)
		if err != nil {
			return outcome, err
		}
		if skip {
			outcome.Skipped = true
			outcome.Reason = reason
			return outcome, nil
		}
		outcome.ResolvedDestination = resolvedDst
		outcome.Renamed = outcome.Renamed || renamed
		outcome.Reason = reason
		err = renameFileNoReplace(src, resolvedDst)
	}
	if err == nil {
		outcome.Overwritten = isOverwriteReason(reason)
		InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
		return outcome, nil
	}
	crossDevice := isCrossDeviceRenameError(err)
	mergeExistingDirectory := info.IsDir() && (isOverwriteReason(reason) || opts.ConflictPolicy == ConflictNewer) && canMergeDirectoryAfterRename(err, resolvedDst)
	if !crossDevice && !mergeExistingDirectory {
		return outcome, fmt.Errorf("cannot move %q to %q: %w", src, resolvedDst, err)
	}
	outcome.CrossDeviceFallback = crossDevice
	sourceSnapshot, err := captureMoveSource(opts.Context, src)
	if err != nil {
		return outcome, fmt.Errorf("cannot move %q to %q: snapshot source: %w", src, resolvedDst, err)
	}
	if info.IsDir() {
		copyOutcome, copyErr := CopyDirWithOptions(src, resolvedDst, opts)
		if copyErr != nil {
			return outcome, copyErr
		}
		outcome.ResolvedDestination = copyOutcome.ResolvedDestination
		outcome.Renamed = outcome.Renamed || copyOutcome.Renamed
		outcome.Overwritten = copyOutcome.Overwritten
		if copyOutcome.Reason != "" {
			outcome.Reason = copyOutcome.Reason
		}
		outcome.BytesTransferred = copyOutcome.BytesTransferred
		if copyOutcome.Skipped {
			outcome.Skipped = true
			return outcome, fmt.Errorf("move incomplete: source %q retained because copying skipped existing items", src)
		}
	} else {
		copyOutcome, copyErr := CopyWithOptions(src, resolvedDst, opts)
		if copyErr != nil {
			return outcome, copyErr
		}
		outcome.ResolvedDestination = copyOutcome.ResolvedDestination
		outcome.Renamed = outcome.Renamed || copyOutcome.Renamed
		outcome.Overwritten = copyOutcome.Overwritten
		if copyOutcome.Reason != "" {
			outcome.Reason = copyOutcome.Reason
		}
		outcome.BytesTransferred = copyOutcome.BytesTransferred
		if copyOutcome.Skipped {
			outcome.Skipped = true
			return outcome, fmt.Errorf("move incomplete: source %q retained because copying skipped existing items", src)
		}
	}

	if err := opts.Context.Err(); err != nil {
		return outcome, err
	}
	if err := sourceSnapshot.verify(opts.Context, src); err != nil {
		return outcome, fmt.Errorf("move incomplete: source %q retained after copy because it changed: %w", src, err)
	}
	if err := os.RemoveAll(src); err != nil {
		return outcome, fmt.Errorf("cannot move %q to %q: remove source after copy fallback: %w", src, resolvedDst, err)
	}
	InvalidateDirCache(filepath.Dir(src), filepath.Dir(resolvedDst))
	return outcome, nil
}

func Rename(src, newName string) error {
	if newName == "" || newName == "." || newName == ".." || filepath.Base(newName) != newName || strings.ContainsRune(newName, 0) {
		return fmt.Errorf("cannot rename: %q must be a single filename", newName)
	}
	dir := filepath.Dir(src)
	dst := filepath.Join(dir, newName)
	if filepath.Clean(src) == dst {
		_, err := os.Lstat(src)
		return err
	}
	if err := renameNoReplace(src, dst); err != nil {
		return fmt.Errorf("cannot rename %q to %q: %w", src, newName, err)
	}
	InvalidateDirCache(dir)
	return nil
}

func Delete(path string) error {
	_, err := DeleteWithResult(path)
	return err
}

// DeleteWithResult moves the item to Trash and returns its actual Trash entry.
func DeleteWithResult(path string) (TrashEntry, error) {
	if err := util.EnsureNoSymlinkLoop(path); err != nil {
		return TrashEntry{}, err
	}
	entry, err := TrashWithResult(path)
	if err != nil {
		return TrashEntry{}, fmt.Errorf("cannot delete (trash) %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(path))
	return entry, nil
}

func PermanentDelete(path string) error {
	if path == "" {
		return fmt.Errorf("cannot permanently delete: empty path")
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("cannot permanently delete %q: resolve path: %w", path, err)
	}
	absPath = filepath.Clean(absPath)
	if isFilesystemRoot(absPath) {
		return fmt.Errorf("refusing to permanently delete filesystem root %q", absPath)
	}
	if _, err := os.Lstat(absPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("cannot permanently delete %q: inspect path: %w", path, err)
	}
	isMountRoot, err := isMountedFilesystemRoot(absPath)
	if err != nil {
		return fmt.Errorf("cannot permanently delete %q: inspect mount: %w", path, err)
	}
	if isMountRoot {
		return fmt.Errorf("refusing to permanently delete mounted filesystem root %q", absPath)
	}
	hasNestedMount, err := containsNestedMountedFilesystem(absPath)
	if err != nil {
		return fmt.Errorf("cannot permanently delete %q: inspect nested mounts: %w", path, err)
	}
	if hasNestedMount {
		return fmt.Errorf("refusing to permanently delete %q because it contains a mounted filesystem", absPath)
	}
	if err := util.EnsureNoSymlinkLoop(path); err != nil {
		return err
	}
	if err := os.RemoveAll(absPath); err != nil {
		return fmt.Errorf("cannot permanently delete %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(absPath))
	return nil
}

func isFilesystemRoot(path string) bool {
	cleaned := filepath.Clean(path)
	return filepath.Dir(cleaned) == cleaned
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
	parent := filepath.Dir(trimmed)
	if err := util.EnsureNoSymlinkLoop(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return fmt.Errorf("cannot create file: mkdir %q: %w", filepath.Dir(trimmed), err)
	}
	f, err := os.OpenFile(trimmed, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("cannot create file %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(trimmed))
	return f.Close()
}

// CreateSymlink creates a symbolic link without replacing an existing path.
// The target string is stored verbatim, so relative and dangling links retain
// their usual filesystem semantics.
func CreateSymlink(target, path string) error {
	if target == "" {
		return fmt.Errorf("cannot create symlink: empty target")
	}
	if path == "" {
		return fmt.Errorf("cannot create symlink: empty link path")
	}
	path, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return fmt.Errorf("cannot resolve symlink path: %w", err)
	}
	parent := filepath.Dir(path)
	if err := util.EnsureNoSymlinkLoop(parent); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return fmt.Errorf("cannot create symlink parent %q: %w", parent, err)
	}
	if err := createSymlink(target, path); err != nil {
		return fmt.Errorf("cannot create symlink %q -> %q: %w", path, target, err)
	}
	InvalidateDirCache(parent)
	return nil
}

// Touch creates a missing file and updates the modification time of an existing
// path, matching the familiar shell command while keeping creation cache-safe.
func Touch(path string) error {
	if path == "" {
		return fmt.Errorf("cannot touch: empty path")
	}
	trimmed := strings.TrimRight(path, string(filepath.Separator))
	if trimmed == "" {
		return fmt.Errorf("cannot touch: invalid file path %q", path)
	}
	if err := util.EnsureNoSymlinkLoop(trimmed); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(trimmed), 0755); err != nil {
		return fmt.Errorf("cannot touch: mkdir %q: %w", filepath.Dir(trimmed), err)
	}
	now := time.Now()
	f, err := os.OpenFile(trimmed, os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("cannot touch %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chtimes(trimmed, now, now); err != nil {
		return fmt.Errorf("cannot touch %q: %w", path, err)
	}
	InvalidateDirCache(filepath.Dir(trimmed))
	return nil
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
		if opts.ConflictPolicy == ConflictNewer {
			// Directory mtimes reflect child changes, so compare files individually.
			return dst, false, "", false, nil
		}
		return resolveExistingTarget(src, dst, existing, opts)
	}
	return dst, false, "", false, nil
}

func resolveMoveDestination(src, dst string, srcInfo stdfs.FileInfo, opts CopyOptions) (string, bool, string, bool, error) {
	if existing, err := os.Lstat(dst); err == nil {
		if srcInfo.IsDir() && existing.IsDir() && opts.ConflictPolicy == ConflictNewer {
			return dst, false, "", false, nil
		}
		return resolveExistingTarget(src, dst, existing, opts)
	}
	return dst, false, "", false, nil
}

func isDirectoryCollision(err error) bool {
	return errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, os.ErrExist)
}

func canMergeDirectoryAfterRename(err error, destination string) bool {
	// Windows can report access denied when renaming onto an existing
	// directory. Verify the target before treating that error as a merge.
	if !isDirectoryCollision(err) && !(runtime.GOOS == "windows" && errors.Is(err, os.ErrPermission)) {
		return false
	}
	info, statErr := os.Lstat(destination)
	return statErr == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0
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

	if opts.ConflictPolicy == ConflictOverwrite {
		return dst, false, "overwrite", false, nil
	}
	return "", false, "", false, ValidateConflictPolicy(opts.ConflictPolicy)
}

func uniqueSiblingPath(path string) string {
	dir := filepath.Dir(path)
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if base == "" {
		base, ext = name, ""
	}
	for i := 1; i < 10000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", base, i, ext))
		if _, err := os.Lstat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s (copy %d)%s", base, time.Now().UnixNano(), ext))
}

func ensureDestinationNotNested(src, dst string) error {
	cleanSrc, err := canonicalDestination(src)
	if err != nil {
		return err
	}
	cleanDst, err := canonicalDestination(dst)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(cleanSrc, cleanDst)
	if err != nil {
		return err
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("cannot copy dir: destination %q is inside source %q", dst, src)
	}
	return nil
}

// Resolve existing ancestors as well as paths whose final components do not yet exist.
func canonicalDestination(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return resolved, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	parent := filepath.Dir(absolute)
	if parent == absolute {
		return "", err
	}
	resolved, err = canonicalDestination(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filepath.Base(absolute)), nil
}

func prepareCopyDirectory(path string, mode stdfs.FileMode, allowExisting, preserveExistingMode bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	creationMode := mode.Perm() | 0o700
	if err := os.Mkdir(path, creationMode); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrExist) || !allowExisting {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("destination %q is not a directory", path)
	}
	if preserveExistingMode {
		return nil
	}
	return os.Chmod(path, creationMode)
}

type moveSourceSnapshot struct {
	info       stdfs.FileInfo
	linkTarget string
	tree       string
}

func captureMoveSource(ctx context.Context, path string) (moveSourceSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return moveSourceSnapshot{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return moveSourceSnapshot{}, err
	}
	snapshot := moveSourceSnapshot{info: info}
	if info.IsDir() {
		snapshot.tree, err = DirectoryFingerprintContext(ctx, path)
	} else if info.Mode()&os.ModeSymlink != 0 {
		snapshot.linkTarget, err = os.Readlink(path)
	}
	return snapshot, err
}

func (snapshot moveSourceSnapshot) verify(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(snapshot.info, current) || snapshot.info.Mode() != current.Mode() || snapshot.info.Size() != current.Size() || !snapshot.info.ModTime().Equal(current.ModTime()) {
		return fmt.Errorf("source metadata changed")
	}
	if current.IsDir() {
		fingerprint, err := DirectoryFingerprintContext(ctx, path)
		if err != nil {
			return err
		}
		if fingerprint != snapshot.tree {
			return fmt.Errorf("source directory contents changed")
		}
	} else if current.Mode()&os.ModeSymlink != 0 {
		linkTarget, err := os.Readlink(path)
		if err != nil {
			return err
		}
		if linkTarget != snapshot.linkTarget {
			return fmt.Errorf("source symlink target changed")
		}
	}
	return nil
}

// DirectoryFingerprint computes a tree fingerprint without a cancellation context.
func DirectoryFingerprint(root string) (string, error) {
	return DirectoryFingerprintContext(context.Background(), root)
}

// DirectoryFingerprintContext records a tree's names, types, sizes, timestamps, and symlink targets.
func DirectoryFingerprintContext(ctx context.Context, root string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	hash := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry stdfs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00%d\x00%d\x00", rel, info.Mode(), info.Size(), info.ModTime().UnixNano())
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(hash, "%s\x00", target)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func copyFileContents(src, dst string, srcInfo stdfs.FileInfo, bufferSize int, ctx context.Context, progress func(int64), allowOverwrite bool) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	// Stage in the destination directory so publication is a single rename.
	// Never truncate an existing file or follow a destination symlink.
	staging, err := os.MkdirTemp(filepath.Dir(dst), ".ofiles-copy-*")
	if err != nil {
		return 0, fmt.Errorf("cannot copy: stage destination %q: %w", dst, err)
	}
	defer os.RemoveAll(staging)
	temporary := filepath.Join(staging, "content")
	if srcInfo.Mode()&os.ModeSymlink != 0 {
		linkTarget, err := os.Readlink(src)
		if err != nil {
			return 0, fmt.Errorf("cannot copy symlink %q: %w", src, err)
		}
		if err := os.Symlink(linkTarget, temporary); err != nil {
			return 0, err
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		return 0, publishCopiedFile(temporary, dst, allowOverwrite)
	}

	if dstInfo, err := os.Lstat(dst); err == nil && os.SameFile(srcInfo, dstInfo) {
		return 0, errCopySameFile
	}

	source, err := openCopySource(src, srcInfo)
	if err != nil {
		return 0, fmt.Errorf("cannot copy: open source %q: %w", src, err)
	}
	defer source.Close()
	initialInfo, err := source.Stat()
	if err != nil {
		return 0, fmt.Errorf("cannot copy: stat opened source %q: %w", src, err)
	}
	if !sameCopySourceState(srcInfo, initialInfo) {
		return 0, fmt.Errorf("cannot copy: source %q changed before transfer", src)
	}

	temporaryMode := srcInfo.Mode().Perm() | 0o600
	destination, err := os.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, temporaryMode)
	if err != nil {
		return 0, fmt.Errorf("cannot copy: open destination %q: %w", dst, err)
	}
	defer destination.Close()

	buf := make([]byte, bufferSize)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		n, readErr := source.Read(buf)
		if n > 0 {
			copied, err := destination.Write(buf[:n])
			written += int64(copied)
			if copied > 0 && progress != nil {
				progress(int64(copied))
			}
			if err != nil {
				return written, fmt.Errorf("cannot copy: write to %q: %w", dst, err)
			}
			if copied != n {
				return written, fmt.Errorf("cannot copy: write to %q: %w", dst, io.ErrShortWrite)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return written, fmt.Errorf("cannot copy: read from %q: %w", src, readErr)
		}
	}
	finalInfo, err := source.Stat()
	if err != nil {
		return written, fmt.Errorf("cannot copy: restat source %q: %w", src, err)
	}
	if !sameCopySourceState(initialInfo, finalInfo) || written != initialInfo.Size() {
		return written, fmt.Errorf("cannot copy: source %q changed during transfer", src)
	}
	if err := destination.Sync(); err != nil {
		return written, fmt.Errorf("cannot copy: sync %q: %w", dst, err)
	}
	if err := applyCopiedMetadata(temporary, srcInfo); err != nil {
		return written, fmt.Errorf("cannot copy: preserve metadata for %q: %w", dst, err)
	}
	if err := destination.Sync(); err != nil {
		return written, fmt.Errorf("cannot copy: sync metadata for %q: %w", dst, err)
	}
	if err := destination.Close(); err != nil {
		return written, fmt.Errorf("cannot copy: close %q: %w", dst, err)
	}
	if err := ctx.Err(); err != nil {
		return written, err
	}
	if err := publishCopiedFile(temporary, dst, allowOverwrite); err != nil {
		return written, fmt.Errorf("cannot copy: publish %q: %w", dst, err)
	}
	return written, nil
}

func sameCopySourceState(before, after stdfs.FileInfo) bool {
	return os.SameFile(before, after) && before.Mode() == after.Mode() && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

func openCopySource(path string, expected stdfs.FileInfo) (*os.File, error) {
	source, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	actual, err := source.Stat()
	if err != nil {
		_ = source.Close()
		return nil, err
	}
	pathInfo, err := os.Lstat(path)
	if err != nil {
		_ = source.Close()
		return nil, err
	}
	if !actual.Mode().IsRegular() || !pathInfo.Mode().IsRegular() || !sameCopySourceState(expected, actual) || !os.SameFile(expected, pathInfo) {
		_ = source.Close()
		return nil, errors.New("source changed before copy")
	}
	return source, nil
}

func publishCopiedFile(temporary, dst string, allowOverwrite bool) error {
	if allowOverwrite {
		return os.Rename(temporary, dst)
	}
	return publishNoReplace(temporary, dst)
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
