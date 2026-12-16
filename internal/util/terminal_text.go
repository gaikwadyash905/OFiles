package util

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Base64IfInvalidUTF8 returns the original bytes in standard Base64 only when
// value is not valid UTF-8, allowing machine-readable path fields to round-trip.
func Base64IfInvalidUTF8(value string) string {
	if utf8.ValidString(value) {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(value))
}

// SafeTerminalText makes filesystem-derived labels safe to embed in a TUI.
// It exposes controls, bidi formatting, and Unicode line separators as escapes.
func SafeTerminalText(value string) string {
	var b strings.Builder
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, "\\x%02x", value[0])
			value = value[1:]
			continue
		}
		if IsUnsafeTerminalLabelRune(r) {
			AppendTerminalRuneEscape(&b, r)
		} else {
			b.WriteRune(r)
		}
		value = value[size:]
	}
	return b.String()
}

// IsUnsafeTerminalLabelRune identifies runes that can inject terminal control,
// line-break, or bidirectional reordering behavior into a displayed label.
func IsUnsafeTerminalLabelRune(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || isInvisibleOrBidiFormatRune(r)
}

func isInvisibleOrBidiFormatRune(r rune) bool {
	return r == '\u061c' || r == '\u200b' || r >= '\u200e' && r <= '\u200f' ||
		r >= '\u202a' && r <= '\u202e' || r >= '\u2060' && r <= '\u2064' ||
		r >= '\u2066' && r <= '\u206f' || r == '\ufeff'
}

// AppendTerminalRuneEscape writes a visible textual representation of an unsafe rune.
func AppendTerminalRuneEscape(b *strings.Builder, r rune) {
	switch {
	case r <= 0xff:
		fmt.Fprintf(b, "\\x%02x", r)
	case r <= 0xffff:
		fmt.Fprintf(b, "\\u%04x", r)
	default:
		fmt.Fprintf(b, "\\u{%x}", r)
	}
}
