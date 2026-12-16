package util

import (
	"reflect"
	"testing"
)

func TestClipboardCommandsForPlatform(t *testing.T) {
	tests := []struct {
		name    string
		goos    string
		wayland string
		display string
		want    []clipboardCommand
	}{
		{name: "macOS", goos: "darwin", want: []clipboardCommand{{name: "pbcopy"}}},
		{name: "Windows", goos: "windows", want: []clipboardCommand{{name: "clip"}}},
		{name: "Wayland", goos: "linux", wayland: "wayland-1", want: []clipboardCommand{{name: "wl-copy"}}},
		{name: "X11", goos: "linux", display: ":0", want: []clipboardCommand{
			{name: "xclip", args: []string{"-selection", "clipboard"}},
			{name: "xsel", args: []string{"--clipboard", "--input"}},
		}},
		{name: "Wayland with X11 fallback", goos: "linux", wayland: "wayland-1", display: ":0", want: []clipboardCommand{
			{name: "wl-copy"},
			{name: "xclip", args: []string{"-selection", "clipboard"}},
			{name: "xsel", args: []string{"--clipboard", "--input"}},
		}},
		{name: "Linux without a display", goos: "linux", want: []clipboardCommand{}},
		{name: "unsupported platform", goos: "freebsd"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clipboardCommandsFor(tt.goos, tt.wayland, tt.display); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("clipboardCommandsFor() = %#v, want %#v", got, tt.want)
			}
		})
	}
}
