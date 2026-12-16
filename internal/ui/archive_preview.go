package ui

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	archivePreviewEntryLimit = 300
	archivePreviewByteLimit  = 32 * 1024
	archivePreviewReadLimit  = 64 * 1024 * 1024
	archivePreviewZipLimit   = 64 * 1024 * 1024
)

const archivePreviewLimitNotice = "\n… preview limit reached\n"
const archivePreviewStoppedNotice = "\n… listing stopped before end of archive\n"

func supportsArchivePreview(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".zip") || strings.HasSuffix(lower, ".tar") ||
		strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
}

func archivePreviewCmd(ctx context.Context, path string, token int64) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		text, err := readArchivePreview(path)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			text = "Cannot preview archive: " + err.Error()
		}
		return TextPreviewMsg{Token: token, Text: text}
	}
}

func readArchivePreview(path string) (string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip":
		return readZipPreview(path)
	case ".tar":
		return readTarFilePreview(path, false)
	case ".gz":
		if strings.HasSuffix(strings.ToLower(path), ".tar.gz") {
			return readTarFilePreview(path, true)
		}
	case ".tgz":
		return readTarFilePreview(path, true)
	}
	return "", errors.New("unsupported archive format")
}

func readZipPreview(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	if info.Size() > archivePreviewZipLimit {
		return "", errors.New("ZIP archive is larger than the 64 MiB preview limit")
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer archive.Close()

	var b strings.Builder
	fmt.Fprintf(&b, "Archive: %s\nEntries: %d\n\n", safeTerminalText(filepath.Base(path)), len(archive.File))
	limit := min(len(archive.File), archivePreviewEntryLimit)
	truncated := len(archive.File) > limit
	for _, entry := range archive.File[:limit] {
		if b.Len()+len(archivePreviewStoppedNotice) >= archivePreviewByteLimit {
			truncated = true
			break
		}
		name := safeTerminalText(filepath.ToSlash(entry.Name))
		kind := ""
		if entry.FileInfo().IsDir() {
			kind = "/"
		}
		line := fmt.Sprintf("%-7s %s%s\n", formatArchiveEntrySize(entry.UncompressedSize64), truncate(name, 180), kind)
		if b.Len()+len(line)+len(archivePreviewStoppedNotice) > archivePreviewByteLimit {
			truncated = true
			break
		}
		b.WriteString(line)
	}
	if truncated {
		b.WriteString(archivePreviewLimitNotice)
	}
	return b.String(), nil
}

func formatArchiveEntrySize(size uint64) string {
	if size > uint64(1<<63-1) {
		return ">8 EiB"
	}
	return formatSize(int64(size))
}

func readTarFilePreview(path string, compressed bool) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	var reader io.Reader = io.LimitReader(file, archivePreviewReadLimit)
	if compressed {
		gzipReader, err := gzip.NewReader(reader)
		if err != nil {
			return "", err
		}
		defer gzipReader.Close()
		reader = io.LimitReader(gzipReader, archivePreviewReadLimit)
	}
	return readTarPreview(reader, filepath.Base(path))
}

func readTarPreview(reader io.Reader, archiveName string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "Archive: %s\n", safeTerminalText(archiveName))
	archive := tar.NewReader(reader)
	entries := 0
	for entries < archivePreviewEntryLimit && b.Len() < archivePreviewByteLimit {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			fmt.Fprintf(&b, "Entries: %d\n", entries)
			return b.String(), nil
		}
		if err != nil {
			if b.Len() > 0 {
				b.WriteString(archivePreviewStoppedNotice)
				return b.String(), nil
			}
			return "", err
		}
		name := safeTerminalText(filepath.ToSlash(header.Name))
		kind := ""
		if header.Typeflag == tar.TypeDir {
			kind = "/"
		}
		line := fmt.Sprintf("%-7s %s%s\n", formatSize(header.Size), truncate(name, 180), kind)
		if b.Len()+len(line)+len(archivePreviewStoppedNotice) > archivePreviewByteLimit {
			break
		}
		b.WriteString(line)
		entries++
	}
	b.WriteString(archivePreviewLimitNotice)
	return b.String(), nil
}
