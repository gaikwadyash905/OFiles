package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

const externalOpenCaptureEnv = "OFILES_TEST_EXTERNAL_OPEN_CAPTURE"

// A copied test executable acts as the native opener in the process-level test.
func init() {
	capture := os.Getenv(externalOpenCaptureEnv)
	if capture == "" {
		return
	}
	file, err := os.Create(capture)
	if err != nil {
		os.Exit(1)
	}
	if err := json.NewEncoder(file).Encode(os.Args[1:]); err != nil {
		_ = file.Close()
		os.Exit(1)
	}
	if err := file.Close(); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestExternalOpenRunsNativeOpenerWithPathAsArgument(t *testing.T) {
	name := "xdg-open"
	wantArgs := func(path string) []string { return []string{path} }
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name = "rundll32.exe"
		wantArgs = func(path string) []string { return []string{"url.dll,FileProtocolHandler", path} }
	case "linux":
	default:
		t.Skipf("no native opener configured for %s", runtime.GOOS)
	}

	binDir := t.TempDir()
	helperPath := filepath.Join(binDir, name)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helperPath, data, 0o700); err != nil {
		t.Fatal(err)
	}

	capture := filepath.Join(t.TempDir(), "opener arguments.json")
	t.Setenv(externalOpenCaptureEnv, capture)
	pathList := binDir
	if current := os.Getenv("PATH"); current != "" {
		pathList += string(os.PathListSeparator) + current
	}
	t.Setenv("PATH", pathList)

	selected := filepath.Join(t.TempDir(), "project (safe) $(literal).txt")
	command := newExternalOpenCommand(selected)
	if err := command.Run(); err != nil {
		t.Fatalf("native opener command: %v", err)
	}
	data, err = os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode captured opener arguments %q: %v", data, err)
	}
	if want := wantArgs(selected); !reflect.DeepEqual(got, want) {
		t.Fatalf("native opener args = %#v, want %#v", got, want)
	}
}
