package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

const shellHelperModeEnv = "OFILES_TEST_SHELL_HELPER_MODE"

// The native test binary doubles as a command invoked through the real shell.
// No POSIX utilities are required when these tests run under Windows cmd.exe.
func init() {
	mode := os.Getenv(shellHelperModeEnv)
	if mode == "" {
		return
	}
	var err error
	switch mode {
	case "args":
		err = json.NewEncoder(os.Stdout).Encode(os.Args[1:])
	case "cwd":
		var cwd string
		cwd, err = os.Getwd()
		if err == nil {
			_, err = fmt.Fprintln(os.Stdout, cwd)
		}
	case "large-output":
		_, err = os.Stdout.Write(bytes.Repeat([]byte{'x'}, maxExternalStdout*2))
	case "payload-stdin":
		value, exists := os.LookupEnv("OFILES_PAYLOAD")
		if !exists {
			value = "unset"
		}
		_, err = fmt.Fprintln(os.Stdout, value)
		if err == nil {
			_, err = io.Copy(os.Stdout, os.Stdin)
		}
	case "payload-env":
		_, err = fmt.Fprint(os.Stdout, os.Getenv("OFILES_PAYLOAD"))
	case "wait":
		if started := os.Getenv("OFILES_TEST_SHELL_STARTED"); started != "" {
			err = os.WriteFile(started, []byte("started"), 0o600)
		}
		if err == nil {
			time.Sleep(30 * time.Second)
		}
	case "spawn-child":
		child := exec.Command(os.Args[0])
		child.Env = setCommandEnv(os.Environ(), shellHelperModeEnv, "probe-child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		err = child.Run()
	case "probe-child":
		err = os.WriteFile(os.Getenv("OFILES_TEST_SHELL_STARTED"), []byte("started"), 0o600)
		if err == nil {
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				if _, probeErr := os.Stat(os.Getenv("OFILES_TEST_SHELL_CONTINUE")); probeErr == nil {
					err = os.WriteFile(os.Getenv("OFILES_TEST_SHELL_FINISHED"), []byte("finished"), 0o600)
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
	default:
		os.Exit(2)
	}
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

func shellTestHelper(t *testing.T, mode string) string {
	t.Helper()
	binDir := filepath.Join(t.TempDir(), "shell helpers")
	if err := os.Mkdir(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := "ofiles-shell-test-helper"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, name), data, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SHELL", "")
	t.Setenv(shellHelperModeEnv, mode)
	return name
}
