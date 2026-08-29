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
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/gaikwadyash905/OFiles/internal/config"
)

type ExtensionHookResultMsg struct {
	Event   string
	Action  string
	Allowed bool
	Message string
	Err     error
	Items   []jobItem
	Opts    FileOpOptions
}

type extensionSurface struct {
	hooks            []config.HookConfig
	previewProviders []config.PreviewProviderConfig
	hookTimeout      time.Duration
	previewTimeout   time.Duration
}

func newExtensionSurface(cfg *config.Config) *extensionSurface {
	if cfg == nil {
		cfg = config.Default()
	}
	return &extensionSurface{
		hooks:            append([]config.HookConfig(nil), cfg.Hooks...),
		previewProviders: append([]config.PreviewProviderConfig(nil), cfg.PreviewProviders...),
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
		return ExtensionHookResultMsg{Event: "before-copy", Action: action, Allowed: allowed, Message: message, Err: err, Items: append([]jobItem(nil), items...), Opts: opts}
	}
}

func (s *extensionSurface) previewCmd(cwd, name string, token int64) tea.Cmd {
	provider := s.findPreviewProvider(name)
	if provider == nil {
		return nil
	}
	return func() tea.Msg {
		path := filepath.Join(cwd, name)
		preview, err := s.renderPreview(provider, cwd, name, path)
		if err != nil {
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

func (s *extensionSurface) renderPreview(provider *config.PreviewProviderConfig, cwd, name, path string) (string, error) {
	if provider == nil {
		return "", errors.New("missing preview provider")
	}
	if provider.Command == "" && provider.Name == "builtin-text" {
		return builtinTextPreview(path)
	}

	timeout := timeoutFromMS(provider.TimeoutMS, s.previewTimeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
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
	response, stderr, err := runExternalPayload(ctx, command, payload)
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
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	input, err := json.Marshal(payload)
	if err != nil {
		return "", "", err
	}
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("OFILES_PAYLOAD=%s", string(input)),
	)
	if cwd, ok := payload["cwd"].(string); ok {
		cmd.Env = append(cmd.Env, fmt.Sprintf("OFILES_CWD=%s", cwd))
	}
	if name, ok := payload["name"].(string); ok {
		cmd.Env = append(cmd.Env, fmt.Sprintf("OFILES_NAME=%s", name))
	}
	if path, ok := payload["path"].(string); ok {
		cmd.Env = append(cmd.Env, fmt.Sprintf("OFILES_PATH=%s", path))
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	return stdout.String(), stderr.String(), err
}

func builtinTextPreview(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !looksTextual(data) {
		return fmt.Sprintf("binary file: %s\nsize: %d bytes", filepath.Base(path), info.Size()), nil
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > 120 {
		lines = append(lines[:120], "[preview truncated]")
	}
	return strings.Join(lines, "\n"), nil
}

func looksTextual(data []byte) bool {
	if len(data) == 0 {
		return true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	return utf8.Valid(data)
}

func isPreviewableTextName(name string) bool {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	switch ext {
	case "", "txt", "md", "go", "json", "yaml", "yml", "toml", "ini", "cfg", "conf", "log", "csv", "ts", "tsx", "js", "jsx", "py", "sh", "xml", "html", "css", "scss", "rb", "rs", "java", "c", "h", "cpp", "hpp":
		return true
	default:
		return false
	}
}
