package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
	"github.com/gaikwadyash905/OFiles/internal/util"
)

type ExtensionHookResultMsg struct {
	Event   string
	Action  string
	Allowed bool
	Message string
	Err     error
	Items   []jobItem
	Opts    FileOpOptions
	RetryOf string
}

type extensionSurface struct {
	hooks            []config.HookConfig
	previewProviders []config.PreviewProviderConfig
	openers          []config.OpenerConfig
	hookTimeout      time.Duration
	previewTimeout   time.Duration
}

const (
	maxExternalStdout   = 1 << 20
	maxExternalStderr   = 64 << 10
	maxInlinePayloadEnv = 32 << 10
)

var errExternalOutputLimit = errors.New("external command output exceeded the capture limit")

type cappedBuffer struct {
	buffer   bytes.Buffer
	limit    int
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if remaining < 0 {
		remaining = 0
	}
	if remaining > 0 {
		_, _ = b.buffer.Write(p[:min(len(p), remaining)])
	}
	if len(p) > remaining {
		b.exceeded = true
	}
	return len(p), nil
}

func newExtensionSurface(cfg *config.Config) *extensionSurface {
	if cfg == nil {
		cfg = config.Default()
	}
	return &extensionSurface{
		hooks:            append([]config.HookConfig(nil), cfg.Hooks...),
		previewProviders: append([]config.PreviewProviderConfig(nil), cfg.PreviewProviders...),
		openers:          append([]config.OpenerConfig(nil), cfg.Openers...),
		hookTimeout:      timeoutFromMS(cfg.HookTimeoutMS, 2*time.Second),
		previewTimeout:   2 * time.Second,
	}
}

func timeoutFromMS(value int, fallback time.Duration) time.Duration {
	if value <= 0 {
		return fallback
	}
	return time.Duration(value) * time.Millisecond
}

func (s *extensionSurface) notify(event string, payload map[string]any) tea.Cmd {
	return func() tea.Msg {
		allowed, message, err := s.runHookSequence(event, payload)
		if err != nil {
			return ExtensionHookResultMsg{Event: event, Allowed: false, Message: err.Error(), Err: err}
		}
		if message != "" || !allowed {
			return ExtensionHookResultMsg{Event: event, Allowed: allowed, Message: message}
		}
		return nil
	}
}

func (s *extensionSurface) requestBeforeCopy(action string, items []jobItem, opts FileOpOptions, payload map[string]any) tea.Cmd {
	retryOf, _ := payload["retry_of"].(string)
	payloadCopy := make(map[string]any, len(payload)+3)
	for key, value := range payload {
		payloadCopy[key] = value
	}
	payloadCopy["action"] = action
	payloadCopy["items"] = items
	payloadCopy["options"] = map[string]any{
		"conflict_policy": string(opts.ConflictPolicy),
		"dry_run":         opts.DryRun,
		"buffer_size":     opts.BufferSize,
		"workers":         opts.Workers,
		"retry_limit":     opts.RetryLimit,
		"resume":          opts.Resume,
	}
	return func() tea.Msg {
		allowed, message, err := s.runHookSequence("before-copy", payloadCopy)
		return ExtensionHookResultMsg{Event: "before-copy", Action: action, Allowed: allowed, Message: message, Err: err, Items: append([]jobItem(nil), items...), Opts: opts, RetryOf: retryOf}
	}
}

func (s *extensionSurface) previewCmd(parent context.Context, cwd, name string, token int64, allowBuiltinText ...bool) tea.Cmd {
	provider := s.findPreviewProvider(name)
	if provider == nil {
		return nil
	}
	if len(allowBuiltinText) > 0 && !allowBuiltinText[0] && provider.Name == "builtin-text" {
		return nil
	}
	return func() tea.Msg {
		path := filepath.Join(cwd, name)
		preview, err := s.renderPreview(parent, provider, cwd, name, path)
		if parent != nil && parent.Err() != nil {
			return nil
		}
		if err != nil {
			if provider.Name != "builtin-text" && (len(allowBuiltinText) == 0 || allowBuiltinText[0]) && isPreviewableTextName(name) {
				if fallback, fallbackErr := builtinTextPreview(path); fallbackErr == nil {
					return PreviewDiffMsg{Token: token, Diff: fallback}
				}
			}
			return PreviewErrorMsg{Token: token, Err: err}
		}
		return PreviewDiffMsg{Token: token, Diff: preview}
	}
}

func (s *extensionSurface) findPreviewProvider(name string) *config.PreviewProviderConfig {
	if len(s.previewProviders) == 0 {
		if isPreviewableTextName(name) {
			return &config.PreviewProviderConfig{Name: "builtin-text"}
		}
		return nil
	}
	lowerName := strings.ToLower(name)
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(lowerName)), ".")
	for i := range s.previewProviders {
		provider := &s.previewProviders[i]
		if providerMatches(provider, lowerName, ext) {
			return provider
		}
	}
	if isPreviewableTextName(name) {
		return &config.PreviewProviderConfig{Name: "builtin-text"}
	}
	return nil
}

func providerMatches(provider *config.PreviewProviderConfig, lowerName, ext string) bool {
	for _, candidate := range provider.Names {
		if strings.ToLower(candidate) == lowerName {
			return true
		}
	}
	for _, candidate := range provider.Extensions {
		if candidate == "*" {
			return true
		}
		if strings.TrimPrefix(strings.ToLower(candidate), ".") == ext {
			return true
		}
	}
	return false
}

func (s *extensionSurface) renderPreview(parent context.Context, provider *config.PreviewProviderConfig, cwd, name, path string) (string, error) {
	if provider == nil {
		return "", errors.New("missing preview provider")
	}
	if provider.Command == "" && provider.Name == "builtin-text" {
		return builtinTextPreview(path)
	}

	timeout := timeoutFromMS(provider.TimeoutMS, s.previewTimeout)
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	payload := map[string]any{
		"event": "preview",
		"cwd":   cwd,
		"name":  name,
		"path":  path,
	}
	stdout, stderr, err := runExternalPayload(ctx, provider.Command, payload)
	if err != nil {
		if strings.TrimSpace(stderr) != "" {
			return "", fmt.Errorf("preview provider failed: %w: %s", err, strings.TrimSpace(stderr))
		}
		return "", err
	}
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" {
		return "", errors.New("empty preview provider output")
	}
	if strings.HasPrefix(trimmed, "{") {
		var response struct {
			Preview string `json:"preview"`
			Text    string `json:"text"`
		}
		if json.Unmarshal([]byte(trimmed), &response) == nil {
			if strings.TrimSpace(response.Preview) != "" {
				return response.Preview, nil
			}
			if strings.TrimSpace(response.Text) != "" {
				return response.Text, nil
			}
		}
	}
	return stdout, nil
}

func (s *extensionSurface) runHookSequence(event string, payload map[string]any) (bool, string, error) {
	matched := s.matchingHooks(event)
	if len(matched) == 0 {
		return true, "", nil
	}
	messages := make([]string, 0, len(matched))
	for _, hook := range matched {
		response, err := s.runHook(event, hook, payload)
		if err != nil {
			return false, strings.Join(messages, "; "), err
		}
		if response.Allow != nil && !*response.Allow {
			return false, response.Message, nil
		}
		if strings.TrimSpace(response.Message) != "" {
			messages = append(messages, response.Message)
		}
	}
	return true, strings.Join(messages, "; "), nil
}

func (s *extensionSurface) matchingHooks(event string) []config.HookConfig {
	if len(s.hooks) == 0 {
		return nil
	}
	matched := make([]config.HookConfig, 0)
	for _, hook := range s.hooks {
		if strings.EqualFold(strings.TrimSpace(hook.Event), event) {
			matched = append(matched, hook)
		}
	}
	return matched
}

type hookResponse struct {
	Allow   *bool  `json:"allow"`
	Message string `json:"message"`
	Preview string `json:"preview"`
	Text    string `json:"text"`
}

func (s *extensionSurface) runHook(event string, hook config.HookConfig, payload map[string]any) (hookResponse, error) {
	command := strings.TrimSpace(hook.Command)
	if command == "" {
		allow := true
		return hookResponse{Allow: &allow}, nil
	}
	timeout := timeoutFromMS(hook.TimeoutMS, s.hookTimeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	workingDir := ""
	if strings.TrimSpace(hook.WorkingDir) != "" {
		base, _ := payload["cwd"].(string)
		if base == "" {
			base, _ = os.Getwd()
		}
		resolvedDir, err := util.ResolvePathLexical(hook.WorkingDir, base)
		if err != nil {
			return hookResponse{}, fmt.Errorf("resolve hook working directory: %w", err)
		}
		workingDir = resolvedDir
	}
	response, stderr, err := runExternalPayloadInDir(ctx, command, payload, workingDir)
	if err != nil {
		if strings.TrimSpace(stderr) != "" {
			return hookResponse{}, fmt.Errorf("hook %s failed: %w: %s", event, err, strings.TrimSpace(stderr))
		}
		return hookResponse{}, fmt.Errorf("hook %s failed: %w", event, err)
	}
	trimmed := strings.TrimSpace(response)
	if trimmed == "" {
		allow := true
		return hookResponse{Allow: &allow}, nil
	}
	if strings.HasPrefix(trimmed, "{") {
		var parsed hookResponse
		if json.Unmarshal([]byte(trimmed), &parsed) == nil {
			if parsed.Allow != nil {
				return parsed, nil
			}
			if parsed.Message != "" || parsed.Preview != "" || parsed.Text != "" {
				allow := true
				parsed.Allow = &allow
				return parsed, nil
			}
		}
	}
	allow := true
	return hookResponse{Allow: &allow, Message: response}, nil
}

func runExternalPayload(ctx context.Context, command string, payload map[string]any) (string, string, error) {
	return runExternalPayloadInDir(ctx, command, payload, "")
}

func runExternalPayloadInDir(ctx context.Context, command string, payload map[string]any, workingDir string) (string, string, error) {
	cmd := newShellCommandContext(ctx, command)
	cmd.Dir = workingDir
	configureCommandCancellation(cmd)
	input, err := json.Marshal(payload)
	if err != nil {
		return "", "", err
	}
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = os.Environ()
	if len(input) <= maxInlinePayloadEnv {
		cmd.Env = setCommandEnv(cmd.Env, "OFILES_PAYLOAD", string(input))
	} else {
		cmd.Env = unsetCommandEnv(cmd.Env, "OFILES_PAYLOAD")
	}
	if cwd, ok := payload["cwd"].(string); ok {
		cmd.Env = setCommandEnv(cmd.Env, "OFILES_CWD", cwd)
	}
	if name, ok := payload["name"].(string); ok {
		cmd.Env = setCommandEnv(cmd.Env, "OFILES_NAME", name)
	}
	if path, ok := payload["path"].(string); ok {
		cmd.Env = setCommandEnv(cmd.Env, "OFILES_PATH", path)
	}
	stdout, stderr, stdoutExceeded, stderrExceeded, err := runCommandBounded(cmd, maxExternalStdout, maxExternalStderr)
	if stdoutExceeded || stderrExceeded {
		return stdout, stderr, errExternalOutputLimit
	}
	return stdout, stderr, err
}

func setCommandEnv(environment []string, key, value string) []string {
	updated := unsetCommandEnv(environment, key)
	return append(updated, key+"="+value)
}

func unsetCommandEnv(environment []string, key string) []string {
	prefix := key + "="
	updated := make([]string, 0, len(environment))
	for _, entry := range environment {
		matches := strings.HasPrefix(entry, prefix)
		if runtime.GOOS == "windows" && len(entry) >= len(prefix) {
			matches = strings.EqualFold(entry[:len(prefix)], prefix)
		}
		if !matches {
			updated = append(updated, entry)
		}
	}
	return updated
}

func runCommandBounded(cmd *exec.Cmd, stdoutLimit, stderrLimit int) (string, string, bool, bool, error) {
	stdout := &cappedBuffer{limit: max(0, stdoutLimit)}
	stderr := &cappedBuffer{limit: max(0, stderrLimit)}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	return stdout.buffer.String(), stderr.buffer.String(), stdout.exceeded, stderr.exceeded, err
}

func builtinTextPreview(path string) (string, error) {
	text, err := readTextPreview(path)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(text, "Binary file ·") || strings.HasPrefix(text, "Preview unavailable") {
		return text, nil
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 120 {
		lines = append(lines[:120], "[preview truncated to 120 lines]")
	}
	return strings.Join(lines, "\n"), nil
}

func isPreviewableTextName(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	if strings.HasPrefix(base, ".env") {
		return true
	}
	switch base {
	case ".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".profile",
		".gitignore", ".gitattributes", ".gitmodules", ".dockerignore",
		".editorconfig", ".npmrc", ".yarnrc", ".buckconfig", "dockerfile",
		"makefile", "gnumakefile", "justfile", "cargo.lock", "go.sum",
		"package-lock.json", "pnpm-lock.yaml", "yarn.lock":
		return true
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(base)), ".")
	switch ext {
	case "", "txt", "md", "markdown", "rst", "go", "mod", "sum", "json", "jsonc", "yaml", "yml", "toml", "ini", "cfg", "conf", "log", "csv", "tsv", "ts", "tsx", "js", "jsx", "mjs", "cjs", "py", "sh", "bash", "zsh", "fish", "xml", "html", "htm", "css", "scss", "sass", "less", "rb", "rs", "java", "kt", "kts", "swift", "cs", "fs", "php", "pl", "lua", "vim", "sql", "graphql", "gql", "vue", "svelte", "proto", "diff", "patch", "c", "h", "cc", "cpp", "hh", "hpp", "cxx", "hxx":
		return true
	default:
		return false
	}
}
