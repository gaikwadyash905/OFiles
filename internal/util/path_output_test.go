package util

import (
	"bytes"
	"errors"
	"testing"
)

func TestWritePathListPreservesNewlinesWithNULDelimiter(t *testing.T) {
	paths := []string{"/tmp/line\nbreak/", "/tmp/ends-with-newline\n"}
	var output bytes.Buffer
	if err := WritePathList(&output, paths, 0); err != nil {
		t.Fatal(err)
	}
	want := "/tmp/line\nbreak/\x00/tmp/ends-with-newline\n\x00"
	if output.String() != want {
		t.Fatalf("NUL-delimited output = %q, want %q", output.String(), want)
	}
}

func TestWritePathListKeepsNewlineDelimiterAsDefault(t *testing.T) {
	paths := []string{"/tmp/one", "/tmp/two"}
	var output bytes.Buffer
	if err := WritePathList(&output, paths, '\n'); err != nil {
		t.Fatal(err)
	}
	if want := "/tmp/one\n/tmp/two\n"; output.String() != want {
		t.Fatalf("newline-delimited output = %q, want %q", output.String(), want)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

func TestWritePathListReturnsWriterErrors(t *testing.T) {
	if err := WritePathList(failingWriter{}, []string{"/tmp/file"}, 0); err == nil {
		t.Fatal("WritePathList swallowed a writer error")
	}
}
