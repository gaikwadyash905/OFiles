package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/fs"
	"github.com/gaikwadyash905/OFiles/internal/models"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

var (
	headlessErrUsage       = errors.New("usage error")
	headlessErrUnsupported = errors.New("unsupported command")
)

type HeadlessOptions struct {
	Cwd           string
	ConfigPath    string
	UseConfig     bool
	JSONL         bool
	Deterministic bool
	ShowIcons     bool
	Exec          []string
	List          bool
	GitStatus     bool
	LogFile       string
	TelemetryFile string
}

type headlessEntry struct {
	Name             string `json:"name"`
	NameBase64       string `json:"name_base64,omitempty"`
	IsDir            bool   `json:"is_dir"`
	IsSymlink        bool   `json:"is_symlink,omitempty"`
	LinkTarget       string `json:"link_target,omitempty"`
	LinkTargetBase64 string `json:"link_target_base64,omitempty"`
}

type headlessGitEntry struct {
	Path       string `json:"path"`
	PathBase64 string `json:"path_base64,omitempty"`
	Code       string `json:"code"`
}

type headlessEvent struct {
	Schema         int                  `json:"schema"`
	Event          string               `json:"event"`
	Command        string               `json:"command,omitempty"`
	Cwd            string               `json:"cwd,omitempty"`
	CwdBase64      string               `json:"cwd_base64,omitempty"`
	Path           string               `json:"path,omitempty"`
	PathBase64     string               `json:"path_base64,omitempty"`
	Message        string               `json:"message,omitempty"`
	Error          string               `json:"error,omitempty"`
	ExitCode       int                  `json:"exit_code,omitempty"`
	Entries        []headlessEntry      `json:"entries,omitempty"`
	GitStatus      []headlessGitEntry   `json:"git_status,omitempty"`
	Conflicts      []string             `json:"conflicts,omitempty"`
	Branch         string               `json:"branch,omitempty"`
	RepoRoot       string               `json:"repo_root,omitempty"`
	RepoRootBase64 string               `json:"repo_root_base64,omitempty"`
	Complete       bool                 `json:"complete,omitempty"`
	Operation      *fs.OperationOutcome `json:"operation,omitempty"`
	Branches       []string             `json:"branches,omitempty"`
	Version        int                  `json:"config_version,omitempty"`
	DurationMS     int64                `json:"duration_ms,omitempty"`
}

type headlessRunner struct {
	opts      HeadlessOptions
	cwd       string
	cfg       *config.Config
	stdout    io.Writer
	stderr    io.Writer
	telemetry *os.File
	logFile   *os.File
	jsonl     bool
}

func RunHeadless(opts HeadlessOptions, stdout, stderr io.Writer) int {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	if opts.Cwd == "" {
		cwd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		opts.Cwd = cwd
	}
	if opts.Deterministic {
		opts.ShowIcons = false
	}

	cfg := config.Default()
	if opts.UseConfig {
		configPath := opts.ConfigPath
		if configPath == "" {
			configPath, _ = config.DefaultPath()
			if configPath == "" {
				configPath = "config/default.json"
			}
		}
		loaded, loadErr := config.LoadOrDefault(configPath)
		if loadErr != nil {
			fmt.Fprintf(stderr, "warning: settings could not be loaded; using defaults: %v\n", loadErr)
			cfg = config.Default()
		} else {
			cfg = loaded
		}
	}
	if cfg == nil {
		cfg = config.Default()
	}
	if opts.Deterministic {
		opts.ShowIcons = false
	}

	runner := &headlessRunner{
		opts:   opts,
		cwd:    opts.Cwd,
		cfg:    cfg,
		stdout: stdout,
		stderr: stderr,
		jsonl:  opts.JSONL,
	}

	if opts.LogFile != "" {
		f, err := os.OpenFile(opts.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		runner.logFile = f
		defer f.Close()
	}
	if opts.TelemetryFile != "" {
		f, err := os.OpenFile(opts.TelemetryFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		runner.telemetry = f
		defer f.Close()
	}

	commands := make([]string, 0, len(opts.Exec)+2)
	if opts.List {
		commands = append(commands, "list")
	}
	if opts.GitStatus {
		commands = append(commands, "git-status")
	}
	commands = append(commands, opts.Exec...)
	if len(commands) == 0 {
		runner.emit(headlessEvent{Schema: 1, Event: "noop", Cwd: runner.cwd, Version: cfg.Version})
		return 0
	}

	for _, command := range commands {
		started := time.Now()
		runner.emit(headlessEvent{Schema: 1, Event: "command_start", Command: command, Cwd: runner.cwd, Message: command, Version: cfg.Version})
		if err := runner.runCommand(command); err != nil {
			exitCode := classifyHeadlessError(err)
			runner.emit(headlessEvent{
				Schema:     1,
				Event:      "command_error",
				Command:    command,
				Cwd:        runner.cwd,
				Message:    err.Error(),
				Error:      err.Error(),
				ExitCode:   exitCode,
				Version:    cfg.Version,
				DurationMS: time.Since(started).Milliseconds(),
			})
			runner.log("command failed: %s: %v", command, err)
			return exitCode
		}
		runner.emit(headlessEvent{
			Schema:     1,
			Event:      "command_done",
			Command:    command,
			Cwd:        runner.cwd,
			Message:    command,
			Version:    cfg.Version,
			DurationMS: time.Since(started).Milliseconds(),
		})
	}

	return 0
}

func (r *headlessRunner) runCommand(commandLine string) error {
	args, err := parseCommandArgs(commandLine)
	if err != nil {
		return fmt.Errorf("%w: %v", headlessErrUsage, err)
	}
	if len(args) == 0 {
		return nil
	}
	cmd := args[0]
	args = normalizeCommandArgs(cmd, args)

	switch cmd {
	case "list", "ls":
		entries, err := fs.ListDir(r.cwd)
		if err != nil {
			return err
		}
		r.emitList(entries)
		return nil
	case "status":
		r.emitStatus()
		return nil
	case "cd":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: cd <path>", headlessErrUsage)
		}
		target, err := util.ResolvePath(args[1], r.cwd)
		if err != nil {
			return err
		}
		isDir, err := util.IsDirectory(target)
		if err != nil {
			return err
		}
		if !isDir {
			return fmt.Errorf("not a directory: %s", target)
		}
		r.cwd = target
		return nil
	case "cp":
		return r.runCopyMove("copy", args[1:], false)
	case "mv":
		return r.runCopyMove("move", args[1:], true)
	case "rename":
		if len(args) < 3 {
			return fmt.Errorf("%w: usage: rename <old> <new>", headlessErrUsage)
		}
		src, err := util.ResolvePath(args[1], r.cwd)
		if err != nil {
			return err
		}
		if err := fs.Rename(src, args[2]); err != nil {
			return err
		}
		return nil
	case "mkdir":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: mkdir <path> [path...]", headlessErrUsage)
		}
		paths, err := util.ResolveMultiplePaths(args[1:], r.cwd)
		if err != nil {
			return err
		}
		for _, target := range paths {
			if err := fs.CreateDir(target); err != nil {
				return err
			}
		}
		return nil
	case "touch":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: touch <path> [path...]", headlessErrUsage)
		}
		paths, err := util.ResolveMultiplePaths(args[1:], r.cwd)
		if err != nil {
			return err
		}
		for _, target := range paths {
			if err := fs.Touch(target); err != nil {
				return err
			}
		}
		return nil
	case "del":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: del <file>", headlessErrUsage)
		}
		target, err := util.ResolvePath(args[1], r.cwd)
		if err != nil {
			return err
		}
		return fs.Delete(target)
	case "pdel":
		var rawPath string
		switch {
		case len(args) == 3 && args[1] == "--confirm=DELETE":
			rawPath = args[2]
		case len(args) == 4 && args[1] == "--confirm" && args[2] == "DELETE":
			rawPath = args[3]
		default:
			return fmt.Errorf("%w: usage: pdel --confirm=DELETE <path>", headlessErrUsage)
		}
		target, err := util.ResolvePath(rawPath, r.cwd)
		if err != nil {
			return err
		}
		return fs.PermanentDelete(target)
	case "git-status", "gs":
		return r.emitGitStatus()
	case "git-add", "ga":
		return r.stagePath(args)
	case "git-unstage", "gu":
		return r.unstagePath(args)
	case "git-branch", "gbr":
		branches, err := fs.ListGitBranches(r.cwd)
		if err != nil {
			return err
		}
		r.emit(headlessEvent{Schema: 1, Event: "git_branches", Cwd: r.cwd, Message: fmt.Sprintf("%d branches", len(branches)), Branches: branches, Version: r.cfg.Version})
		return nil
	case "git-switch", "gco":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: git-switch <branch>", headlessErrUsage)
		}
		if err := fs.SwitchGitBranch(r.cwd, args[1]); err != nil {
			return err
		}
		return nil
	case "git-create", "gcb":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: git-create <branch> [start-point]", headlessErrUsage)
		}
		startPoint := ""
		if len(args) > 2 {
			startPoint = args[2]
		}
		if err := fs.CreateGitBranch(r.cwd, args[1], startPoint); err != nil {
			return err
		}
		return nil
	case "git-difftool", "gd":
		if len(args) < 2 {
			return fmt.Errorf("%w: usage: git-difftool <path>", headlessErrUsage)
		}
		path, err := r.resolveGitPath(args[1])
		if err != nil {
			return err
		}
		if err := fs.OpenGitDiffTool(r.cwd, path); err != nil {
			return err
		}
		return nil
	default:
		return fmt.Errorf("%w: %s", headlessErrUnsupported, cmd)
	}
}

func (r *headlessRunner) runCopyMove(action string, args []string, move bool) error {
	if hasFileOpFlag(args, "--workers", "--resume", "--no-resume") {
		return fmt.Errorf("%w: --workers and --resume are available only for interactive background jobs", headlessErrUsage)
	}
	opts, operands, err := parseFileOpArgs(args, fileOpOptionsFromConfig(r.cfg.FileOps))
	if err != nil {
		return err
	}
	if len(operands) < 2 {
		return fmt.Errorf("%w: usage: %s <source> <dest>", headlessErrUsage, action)
	}
	src, err := util.ResolvePath(operands[0], r.cwd)
	if err != nil {
		return err
	}
	dst, err := util.ResolvePath(operands[1], r.cwd)
	if err != nil {
		return err
	}
	dst, err = util.IfDirAppendBase(src, dst)
	if err != nil {
		return err
	}

	var outcome fs.OperationOutcome
	if move {
		outcome, err = fs.MoveWithOptions(src, dst, opts.copyOptions())
	} else {
		info, statErr := os.Lstat(src)
		if statErr != nil {
			return statErr
		}
		if info.IsDir() {
			outcome, err = fs.CopyDirWithOptions(src, dst, opts.copyOptions())
		} else {
			outcome, err = fs.CopyWithOptions(src, dst, opts.copyOptions())
		}
	}
	if err != nil {
		return err
	}
	r.emit(headlessEvent{Schema: 1, Event: action + "_done", Cwd: r.cwd, Message: outcome.ResolvedDestination, Operation: &outcome, Version: r.cfg.Version})
	return nil
}

func hasFileOpFlag(args []string, flags ...string) bool {
	wanted := make(map[string]bool, len(flags))
	for _, flag := range flags {
		wanted[flag] = true
	}
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		key := arg
		if separator := strings.IndexByte(key, '='); separator >= 0 {
			key = key[:separator]
		}
		if wanted[key] {
			return true
		}
	}
	return false
}

func (r *headlessRunner) stagePath(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("%w: usage: git-add <path>", headlessErrUsage)
	}
	path, err := r.resolveGitPath(args[1])
	if err != nil {
		return err
	}
	return fs.StagePath(r.cwd, path)
}

func (r *headlessRunner) unstagePath(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("%w: usage: git-unstage <path>", headlessErrUsage)
	}
	path, err := r.resolveGitPath(args[1])
	if err != nil {
		return err
	}
	return fs.UnstagePath(r.cwd, path)
}

func (r *headlessRunner) resolveGitPath(raw string) (string, error) {
	absPath, err := util.ResolvePath(raw, r.cwd)
	if err != nil {
		return "", err
	}
	repoRoot, err := fs.GitRepoRoot(r.cwd)
	if err != nil {
		return "", err
	}
	relPath, err := filepath.Rel(repoRoot, absPath)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(relPath, "..") {
		return "", fmt.Errorf("path outside repository: %s", raw)
	}
	return relPath, nil
}

func (r *headlessRunner) emitList(entries []models.FileInfo) {
	out := make([]headlessEntry, 0, len(entries))
	for _, entry := range entries {
		out = append(out, headlessEntry{
			Name:             entry.Name,
			NameBase64:       util.Base64IfInvalidUTF8(entry.Name),
			IsDir:            entry.IsDir,
			IsSymlink:        entry.IsSymlink,
			LinkTarget:       entry.LinkTarget,
			LinkTargetBase64: util.Base64IfInvalidUTF8(entry.LinkTarget),
		})
	}
	if r.jsonl {
		r.emit(headlessEvent{Schema: 1, Event: "list", Cwd: r.cwd, Entries: out, Version: r.cfg.Version})
		return
	}
	for _, entry := range out {
		prefix := ""
		if entry.IsDir {
			prefix = "/"
		}
		fmt.Fprintln(r.stdout, entry.Name+prefix)
	}
}

func (r *headlessRunner) emitStatus() {
	r.emit(headlessEvent{Schema: 1, Event: "status", Cwd: r.cwd, Branch: fs.GetGitBranch(r.cwd), Message: r.cwd, Version: r.cfg.Version})
}

func (r *headlessRunner) emitGitStatus() error {
	snapshot := fs.GetGitStatusSnapshot(r.cwd)
	if snapshot.RepoRoot == "" {
		return fmt.Errorf("not inside a git repository")
	}
	statusKeys := make([]string, 0, len(snapshot.Status))
	for path := range snapshot.Status {
		statusKeys = append(statusKeys, path)
	}
	sort.Strings(statusKeys)
	entries := make([]headlessGitEntry, 0, len(statusKeys))
	for _, path := range statusKeys {
		entries = append(entries, headlessGitEntry{Path: path, PathBase64: util.Base64IfInvalidUTF8(path), Code: snapshot.Status[path]})
	}
	r.emit(headlessEvent{
		Schema:    1,
		Event:     "git_status",
		Cwd:       r.cwd,
		RepoRoot:  snapshot.RepoRoot,
		Branch:    snapshot.Branch,
		Complete:  snapshot.Complete,
		Message:   snapshot.Branch,
		GitStatus: entries,
		Conflicts: append([]string(nil), snapshot.Conflicts...),
		Version:   r.cfg.Version,
	})
	return nil
}

func (r *headlessRunner) emit(event headlessEvent) {
	if event.Schema == 0 {
		event.Schema = 1
	}
	if event.Version == 0 {
		event.Version = r.cfg.Version
	}
	event.CwdBase64 = util.Base64IfInvalidUTF8(event.Cwd)
	event.PathBase64 = util.Base64IfInvalidUTF8(event.Path)
	event.RepoRootBase64 = util.Base64IfInvalidUTF8(event.RepoRoot)
	if r.jsonl {
		_ = r.writeJSONLine(r.stdout, event)
		if r.telemetry != nil {
			_ = r.writeJSONLine(r.telemetry, event)
		}
		return
	}
	fmt.Fprintf(r.stdout, "%s: %s\n", event.Event, event.Message)
	if r.telemetry != nil {
		_ = r.writeJSONLine(r.telemetry, event)
	}
}

func (r *headlessRunner) writeJSONLine(w io.Writer, event headlessEvent) error {
	if w == nil {
		return nil
	}
	enc := json.NewEncoder(w)
	return enc.Encode(event)
}

func (r *headlessRunner) log(format string, args ...any) {
	if r.logFile == nil {
		return
	}
	fmt.Fprintf(r.logFile, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

func classifyHeadlessError(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, headlessErrUsage) {
		return 2
	}
	if errors.Is(err, headlessErrUnsupported) {
		return 6
	}
	if errors.Is(err, os.ErrNotExist) {
		return 3
	}
	if errors.Is(err, os.ErrPermission) {
		return 5
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "conflict"), strings.Contains(message, "unmerged"):
		return 4
	case strings.Contains(message, "usage:"):
		return 2
	case strings.Contains(message, "not a directory"):
		return 3
	default:
		return 1
	}
}
