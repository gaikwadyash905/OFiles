package util

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestSafeTerminalTextEscapesControlsBidiAndLineSeparators(t *testing.T) {
	got := SafeTerminalText("report\u202egnp.exe\u2066\u2028next\u2029line\u200b\u2060\ufeff\x1b")
	want := `report\u202egnp.exe\u2066\u2028next\u2029line\u200b\u2060\ufeff\x1b`
	if got != want {
		t.Fatalf("SafeTerminalText() = %q, want %q", got, want)
	}
	for _, control := range []rune{'\u202e', '\u2066', '\u2028', '\u2029', '\u200b', '\u2060', '\ufeff', '\x1b'} {
		if strings.ContainsRune(got, control) {
			t.Errorf("sanitized text retained U+%04X: %q", control, got)
		}
	}
}

func TestSafeTerminalTextPreservesEmojiJoiners(t *testing.T) {
	const emoji = "developer emoji: 👩‍💻"
	if got := SafeTerminalText(emoji); got != emoji {
		t.Fatalf("SafeTerminalText() = %q, want valid emoji sequence %q", got, emoji)
	}
	var escaped strings.Builder
	AppendTerminalRuneEscape(&escaped, 0x1f600)
	if got := escaped.String(); got != `\u{1f600}` {
		t.Fatalf("supplementary rune escape = %q", got)
	}
}

func TestSafeTerminalTextDistinguishesInvalidUTF8Bytes(t *testing.T) {
	invalid := string([]byte{'a', 0xff, 0xfe, '.', 't', 'x', 't'})
	if got, want := SafeTerminalText(invalid), `a\xff\xfe.txt`; got != want {
		t.Fatalf("invalid UTF-8 filename = %q, want %q", got, want)
	}
	if got, want := SafeTerminalText("a�.txt"), "a�.txt"; got != want {
		t.Fatalf("valid replacement character = %q, want %q", got, want)
	}
}

func TestBase64IfInvalidUTF8PreservesRawBytesOnlyWhenNeeded(t *testing.T) {
	if got := Base64IfInvalidUTF8("valid path/é.txt"); got != "" {
		t.Fatalf("valid UTF-8 unexpectedly got raw-byte field %q", got)
	}
	raw := string([]byte{'n', 'a', 'm', 'e', 0xff})
	got := Base64IfInvalidUTF8(raw)
	decoded, err := base64.StdEncoding.DecodeString(got)
	if err != nil || string(decoded) != raw {
		t.Fatalf("raw-byte Base64 = %q; decoded %q, %v", got, decoded, err)
	}
}
