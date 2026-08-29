package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/gaikwadyash905/OFiles/internal/ui"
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
}

func parseCLI(args []string) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("explorer", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.BoolVar(&opts.headless, "headless", false, "run without opening the TUI")
	fs.BoolVar(&opts.jsonl, "jsonl", false, "emit machine-readable JSON lines")
	fs.BoolVar(&opts.noConfig, "no-config", false, "skip loading and saving config")
	fs.BoolVar(&opts.noIcons, "no-icons", false, "disable icons for deterministic rendering")
	fs.BoolVar(&opts.deterministic, "deterministic", false, "disable icon/font-sensitive rendering")
	fs.StringVar(&opts.configPath, "config", "", "config file path")
	fs.StringVar(&opts.cwd, "cwd", "", "working directory")
	fs.StringVar(&opts.logFile, "log-file", "", "write local logs to a file")
	fs.StringVar(&opts.telemetryFile, "telemetry-file", "", "write local telemetry events to a file")
	fs.BoolVar(&opts.list, "list", false, "headless: list the current directory")
	fs.BoolVar(&opts.gitStatus, "git-status", false, "headless: print git status snapshot")
	fs.BoolVar(&opts.chooseFile, "choose-file", false, "open in file chooser mode (outputs selected file to stdout)")
	fs.BoolVar(&opts.chooseDir, "choose-dir", false, "open in directory chooser mode (outputs selected dir to stdout)")
	fs.BoolVar(&opts.chooseMulti, "choose-multi", false, "open in multi-file chooser mode (outputs selected files to stdout)")
	var execCommands stringSliceFlag
	fs.Var(&execCommands, "exec", "headless command to execute; may be repeated")
	version := fs.Bool("version", false, "print version information")
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if *version {
		fmt.Println("OFiles")
		os.Exit(0)
	}
	opts.exec = append(opts.exec, execCommands...)
	if opts.jsonl {
		opts.headless = true
	}
	if opts.deterministic {
		opts.noIcons = true
	}
	// If a file is passed as positional argument, use its directory as cwd
	if len(fs.Args()) > 0 && opts.cwd == "" {
		opts.cwd = fs.Arg(0)
	}
	return opts, nil
}

func main() {
	opts, err := parseCLI(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}
	startDir := opts.cwd
	if startDir == "" {
		startDir, _ = os.Getwd()
	}
	
	// If startDir is a file, set it to the file's parent directory
	if info, err := os.Stat(startDir); err == nil && !info.IsDir() {
		startDir = filepath.Dir(startDir)
	}

	runHeadless := opts.headless || opts.jsonl || len(opts.exec) > 0 || opts.list || opts.gitStatus
	if runHeadless {
		exitCode := ui.RunHeadless(ui.HeadlessOptions{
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
		}, os.Stdout, os.Stderr)
		os.Exit(exitCode)
	}

	program, err := ui.NewApp(startDir, ui.AppOptions{
		ConfigPath:    opts.configPath,
		UseConfig:     !opts.noConfig,
		ShowIcons:     !opts.noIcons,
		Deterministic: opts.deterministic,
		ChooseFile:    opts.chooseFile,
		ChooseDir:     opts.chooseDir,
		ChooseMulti:   opts.chooseMulti,
	})
	if err != nil {
		log.Fatal(err)
	}
	m, err := program.Run()
	if err != nil {
		log.Fatal(err)
	}

	if app, ok := m.(*ui.App); ok {
		chosen := app.GetChosenPaths()
		if len(chosen) > 0 {
			for _, path := range chosen {
				fmt.Println(path)
			}
		}
	}
}
