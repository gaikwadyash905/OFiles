package ui

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

const textPreviewLimit = 64 * 1024

type TextPreviewMsg struct {
	Token int64
	Text  string
}

func textPreviewCmd(ctx context.Context, path string, token int64) tea.Cmd {
	return func() tea.Msg {
		if ctx.Err() != nil {
			return nil
		}
		text, err := readTextPreview(path)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			text = "Cannot preview: " + err.Error()
		}
		return TextPreviewMsg{Token: token, Text: text}
	}
}

func readTextPreview(path string) (string, error) {
	file, err := openPreviewFile(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "Preview unavailable for this file type", nil
	}
	data, err := io.ReadAll(io.LimitReader(file, textPreviewLimit+1))
	if err != nil {
		return "", err
	}
	truncated := len(data) > textPreviewLimit
	if truncated {
		data = data[:textPreviewLimit]
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return fmt.Sprintf("Binary file · %s", formatSize(info.Size())), nil
	}
	data, validUTF8 := validPreviewUTF8(data, truncated)
	if !validUTF8 {
		return fmt.Sprintf("Binary file · %s", formatSize(info.Size())), nil
	}
	// File content is untrusted terminal input. Keep readable whitespace, never escapes.
	text := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ReplaceAll(string(data), "\r\n", "\n"))
	if text == "" {
		text = "Empty file"
	}
	if truncated {
		text += "\n… preview limited to 64 KiB"
	}
	return text, nil
}

func validPreviewUTF8(data []byte, truncated bool) ([]byte, bool) {
	if utf8.Valid(data) {
		return data, true
	}
	if truncated {
		for suffix := 1; suffix < utf8.UTFMax && suffix <= len(data); suffix++ {
			boundary := len(data) - suffix
			if utf8.Valid(data[:boundary]) && !utf8.FullRune(data[boundary:]) {
				return data[:boundary], true
			}
		}
	}
	return data, false
}

// safeTerminalText makes filesystem-derived labels safe to embed in a TUI.
// Filenames may contain newlines, escapes, and other control runes even though
// they cannot contain a path separator or NUL on Unix.
func safeTerminalText(value string) string {
	return util.SafeTerminalText(value)
}

// safeTerminalOutput preserves line breaks, tabs, and standard SGR color codes
// while escaping other terminal controls in output from files and subprocesses.
func safeTerminalOutput(value string) string {
	value = strings.ToValidUTF8(value, "�")
	runes := []rune(value)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '\x1b' && i+2 < len(runes) && runes[i+1] == '[' {
			end := i + 2
			for end < len(runes) && end-i <= 34 && (runes[end] == ';' || runes[end] >= '0' && runes[end] <= '9') {
				end++
			}
			if end < len(runes) && runes[end] == 'm' && end-i <= 34 && isSafeSGR(string(runes[i+2:end])) {
				b.WriteString(string(runes[i : end+1]))
				i = end
				continue
			}
		}
		if r == '\n' || r == '\t' {
			b.WriteRune(r)
			continue
		}
		if util.IsUnsafeTerminalLabelRune(r) {
			util.AppendTerminalRuneEscape(&b, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isSafeSGR(parameters string) bool {
	if parameters == "" {
		return true
	}
	fields := strings.Split(parameters, ";")
	for i := 0; i < len(fields); i++ {
		code, err := strconv.Atoi(fields[i])
		if err != nil {
			return false
		}
		switch {
		case code == 38 || code == 48:
			if i+1 >= len(fields) {
				return false
			}
			mode, err := strconv.Atoi(fields[i+1])
			if err != nil {
				return false
			}
			switch mode {
			case 5:
				if i+2 >= len(fields) || !validColorChannel(fields[i+2]) {
					return false
				}
				i += 2
			case 2:
				if i+4 >= len(fields) || !validColorChannel(fields[i+2]) || !validColorChannel(fields[i+3]) || !validColorChannel(fields[i+4]) {
					return false
				}
				i += 4
			default:
				return false
			}
		case code == 0 || code == 1 || code == 2 || code == 3 || code == 4 || code == 7 ||
			code == 22 || code == 23 || code == 24 || code == 27 || code == 39 || code == 49 ||
			code >= 30 && code <= 37 || code >= 40 && code <= 47 || code >= 90 && code <= 97 || code >= 100 && code <= 107:
			// Basic foreground/background colors and readable emphasis only.
		default:
			return false
		}
	}
	return true
}

func validColorChannel(value string) bool {
	channel, err := strconv.Atoi(value)
	return err == nil && channel >= 0 && channel <= 255
}

func safeTerminalOutputTruncated(value string, width int) string {
	if width <= 0 {
		return ""
	}
	safe := safeTerminalOutput(value)
	truncated := ansi.Truncate(safe, width, "…")
	if strings.Contains(safe, "\x1b[") && !strings.HasSuffix(truncated, "\x1b[0m") {
		truncated += "\x1b[0m"
	}
	return truncated
}
