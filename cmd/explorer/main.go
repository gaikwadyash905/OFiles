package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/gaikwadyash905/OFiles/internal/ui"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type stringSliceFlag []string

func (f *stringSliceFlag) String() string {
	return strings.Join(*f, ",")
}

func (f *stringSliceFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

type cliOptions struct {
	version       bool
	headless      bool
	jsonl         bool
	noConfig      bool
	noIcons       bool
	deterministic bool
	configPath    string
	cwd           string
	logFile       string
	telemetryFile string
	exec          []string
	list          bool
	gitStatus     bool
	chooseFile    bool
	chooseDir     bool
	chooseMulti   bool
	print0        bool
}

// Override these at release build time with -ldflags -X main.version=... .
var (
	version   = "devel"
	commit    string
	buildDate string
)

func versionOutput() string {
	resolvedVersion, resolvedCommit, resolvedDate := version, commit, buildDate
	modified := false
	if info, ok := debug.ReadBuildInfo(); ok {
		if resolvedVersion == "devel" && info.Main.Version != "" && info.Main.Version != "(devel)" {
			resolvedVersion = info.Main.Version
		}
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				if resolvedCommit == "" {
					resolvedCommit = setting.Value
				}
			case "vcs.modified":
				modified = setting.Value == "true"
			}
		}
	}
	return formatVersionOutput(resolvedVersion, resolvedCommit, resolvedDate, modified)
}

func formatVersionOutput(version, commit, buildDate string, modified bool) string {
	if strings.TrimSpace(version) == "" {
		version = "devel"
	}
	parts := []string{version}
	if commit != "" {
		if len(commit) > 12 {
			commit = commit[:12]
		}
		parts = append(parts, "commit "+commit)
	}
	if buildDate != "" {
		parts = append(parts, "built "+buildDate)
	}
	if modified {
		parts = append(parts, "modified")
	}
	return "OFiles " + strings.Join(parts, " · ")
}

func parseCLI(args []string) (cliOptions, error) {
	return parseCLIWithOutput(args, os.Stderr)
}

func parseCLIWithOutput(args []string, stderr io.Writer) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("ofiles", flag.ContinueOnError)
	// run reports parse errors itself. Suppress flag's automatic copy so the
	// user sees one diagnostic; restore output only for the requested help text.
	fs.SetOutput(io.Discard)
	fs.BoolVar(&opts.headless, "headless", false, "run without opening the TUI")
	fs.BoolVar(&opts.jsonl, "jsonl", false, "emit machine-readable JSON lines")
	fs.BoolVar(&opts.noConfig, "no-config", false, "skip loading and saving config")
	fs.BoolVar(&opts.noIcons, "no-icons", false, "disable icons for deterministic rendering")
	fs.BoolVar(&opts.deterministic, "deterministic", false, "disable icon/font-sensitive rendering")
	fs.StringVar(&opts.configPath, "config", "", "JSON config file path; init.lua beside it is also loaded")
	fs.StringVar(&opts.cwd, "cwd", "", "working directory")
	fs.StringVar(&opts.logFile, "log-file", "", "write local logs to a file")
	fs.StringVar(&opts.telemetryFile, "telemetry-file", "", "write local telemetry events to a file")
	fs.BoolVar(&opts.list, "list", false, "headless: list the current directory")
	fs.BoolVar(&opts.gitStatus, "git-status", false, "headless: print git status snapshot")
	fs.BoolVar(&opts.chooseFile, "choose-file", false, "open in file chooser mode (outputs selected file to stdout)")
	fs.BoolVar(&opts.chooseDir, "choose-dir", false, "open in directory chooser mode (outputs selected dir to stdout)")
	fs.BoolVar(&opts.chooseMulti, "choose-multi", false, "open in multi-file chooser mode (outputs selected files to stdout)")
	fs.BoolVar(&opts.print0, "print0", false, "separate chooser paths with NUL for safe shell use")
	var execCommands stringSliceFlag
	fs.Var(&execCommands, "exec", "headless command to execute; may be repeated")
	fs.BoolVar(&opts.version, "version", false, "print version information")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.SetOutput(stderr)
			fs.Usage()
		}
		return opts, err
	}
	opts.exec = append(opts.exec, execCommands...)
	if opts.jsonl {
		opts.headless = true
	}
	if opts.deterministic {
		opts.noIcons = true
	}
	if fs.NArg() > 1 {
		return opts, fmt.Errorf("expected at most one path")
	}
	if fs.NArg() > 0 && opts.cwd != "" {
		return opts, fmt.Errorf("use either --cwd or a positional path")
	}
	choosers := 0
	for _, enabled := range []bool{opts.chooseFile, opts.chooseDir, opts.chooseMulti} {
		if enabled {
			choosers++
		}
	}
	if choosers > 1 {
		return opts, fmt.Errorf("choose-file, choose-dir and choose-multi are mutually exclusive")
	}
	if choosers > 0 && (opts.headless || len(opts.exec) > 0 || opts.list || opts.gitStatus) {
		return opts, fmt.Errorf("chooser flags require interactive mode")
	}
	if opts.print0 && choosers == 0 {
		return opts, fmt.Errorf("--print0 requires a chooser flag")
	}
	// A positional path is the startup target when --cwd is absent.
	if len(fs.Args()) > 0 && opts.cwd == "" {
		opts.cwd = fs.Arg(0)
	}
	return opts, nil
}

func startupDirectory(path string) (string, string) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path, ""
	}
	if info, err := os.Lstat(absolute); err == nil {
		if info.IsDir() {
			return absolute, ""
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if target, err := os.Stat(absolute); err == nil && target.IsDir() {
				return absolute, ""
			}
		}
		return filepath.Dir(absolute), filepath.Base(absolute)
	}
	return absolute, ""
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseCLIWithOutput(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if opts.version {
		fmt.Fprintln(stdout, versionOutput())
		return 0
	}
	startDir := opts.cwd
	if startDir == "" {
		startDir, _ = os.Getwd()
	}

	startDir, initialSelect := startupDirectory(startDir)

	runHeadless := opts.headless || opts.jsonl || len(opts.exec) > 0 || opts.list || opts.gitStatus
	if runHeadless {
		return ui.RunHeadless(ui.HeadlessOptions{
			Cwd:           startDir,
			ConfigPath:    opts.configPath,
			UseConfig:     !opts.noConfig,
			JSONL:         opts.jsonl,
			Deterministic: opts.deterministic,
			ShowIcons:     !opts.noIcons,
			Exec:          opts.exec,
			List:          opts.list,
			GitStatus:     opts.gitStatus,
			LogFile:       opts.logFile,
			TelemetryFile: opts.telemetryFile,
		}, stdout, stderr)
	}

	program, err := ui.NewApp(startDir, ui.AppOptions{
		ConfigPath:    opts.configPath,
		UseConfig:     !opts.noConfig,
		ShowIcons:     !opts.noIcons,
		Deterministic: opts.deterministic,
		ChooseFile:    opts.chooseFile,
		ChooseDir:     opts.chooseDir,
		ChooseMulti:   opts.chooseMulti,
		InitialSelect: initialSelect,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	m, err := program.Run()
	if app, ok := m.(*ui.App); ok {
		app.Shutdown()
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if app, ok := m.(*ui.App); ok {
		chosen := app.GetChosenPaths()
		if len(chosen) > 0 {
			delimiter := byte('\n')
			if opts.print0 {
				delimiter = 0
			}
			if err := util.WritePathList(stdout, chosen, delimiter); err != nil {
				fmt.Fprintf(stderr, "write chosen paths: %v\n", err)
				return 1
			}
		}
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
