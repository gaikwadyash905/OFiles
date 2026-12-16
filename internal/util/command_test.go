package util

import (
	"reflect"
	"testing"
)

func TestSplitCommandLine(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{name: "plain", input: "nvim --wait file.txt", want: []string{"nvim", "--wait", "file.txt"}},
		{name: "quoted arguments", input: `nvim --cmd 'set nowrap' --title "two words"`, want: []string{"nvim", "--cmd", "set nowrap", "--title", "two words"}},
		{name: "escaped spaces", input: `editor path\ with\ spaces`, want: []string{"editor", "path with spaces"}},
		{name: "windows executable", input: `"C:\Program Files\Neovim\bin\nvim.exe" --wait`, want: []string{`C:\Program Files\Neovim\bin\nvim.exe`, "--wait"}},
		{name: "empty quoted argument", input: `editor "" file`, want: []string{"editor", "", "file"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := SplitCommandLine(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("SplitCommandLine(%q) = %#v, want %#v", test.input, got, test.want)
			}
		})
	}
}

func TestSplitCommandLineRejectsUnfinishedQuoting(t *testing.T) {
	for _, input := range []string{`editor "unfinished`, `editor unfinished\`} {
		if _, err := SplitCommandLine(input); err == nil {
			t.Errorf("SplitCommandLine(%q) accepted malformed command", input)
		}
	}
}
