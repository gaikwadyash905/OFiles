package util

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestCopyToClipboardWithPassesExactTextAndArguments(t *testing.T) {
	value := "/tmp/a b/$(not-a-command)\nsecond line"
	args := []string{"--selection", "clipboard"}
	err := copyToClipboardWith(
		context.Background(), value,
		[]clipboardCommand{{name: "xclip", args: args}},
		func(name string) (string, error) {
			if name != "xclip" {
				t.Fatalf("lookup received %q, want xclip", name)
			}
			return "/helpers/xclip", nil
		},
		func(_ context.Context, path string, gotArgs []string, gotValue string) (string, error) {
			if path != "/helpers/xclip" || !reflect.DeepEqual(gotArgs, args) || gotValue != value {
				t.Fatalf("clipboard call = (%q, %#v, %q)", path, gotArgs, gotValue)
			}
			return "", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCopyToClipboardWithTriesFallbackHelper(t *testing.T) {
	commands := []clipboardCommand{{name: "first"}, {name: "second", args: []string{"--clipboard"}}}
	var tried []string
	err := copyToClipboardWith(
		context.Background(), "payload", commands,
		func(name string) (string, error) { return "/helpers/" + name, nil },
		func(_ context.Context, path string, _ []string, _ string) (string, error) {
			tried = append(tried, path)
			if path == "/helpers/first" {
				return "temporary failure", errors.New("exit status 1")
			}
			return "", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tried, []string{"/helpers/first", "/helpers/second"}) {
		t.Fatalf("clipboard helpers tried = %v", tried)
	}
}
