package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Macro is a recorded sequence of commands that can be replayed.
type Macro struct {
	Name        string   `json:"name"`
	Commands    []string `json:"commands"`
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at"`
	UsageCount  int      `json:"usage_count"`
	Description string   `json:"description"`
}

// Workflow is a named collection of related macros/commands.
type Workflow struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Macros      []string `json:"macros"`   // Macro names
	Commands    []string `json:"commands"` // Inline commands
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at"`
}

type macroPlaybackStepMsg struct{}

func (a *App) continueMacroPlayback() tea.Cmd {
	if a == nil || len(a.macroPlayQueue) == 0 {
		return nil
	}
	return func() tea.Msg { return macroPlaybackStepMsg{} }
}

// MacroStore manages persisted macros and workflows.
type MacroStore struct {
	Macros    map[string]*Macro    `json:"macros"`
	Workflows map[string]*Workflow `json:"workflows"`
}

// NewMacroStore creates an empty macro store.
func NewMacroStore() *MacroStore {
	return &MacroStore{
		Macros:    make(map[string]*Macro),
		Workflows: make(map[string]*Workflow),
	}
}

// MacroStorePath returns the path where macros are persisted.
func MacroStorePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "ofiles", "macros.json"), nil
}

// LoadMacroStore loads persisted macros from disk.
func LoadMacroStore() (*MacroStore, error) {
	path, err := MacroStorePath()
	if err != nil {
		return NewMacroStore(), nil // Return empty store if we can't find config dir
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return NewMacroStore(), nil
		}
		return nil, err
	}

	var store MacroStore
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, err
	}

	if store.Macros == nil {
		store.Macros = make(map[string]*Macro)
	}
	if store.Workflows == nil {
		store.Workflows = make(map[string]*Workflow)
	}

	return &store, nil
}

// Save persists the macro store to disk.
func (ms *MacroStore) Save() error {
	path, err := MacroStorePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(ms, "", "  ")
	if err != nil {
		return err
	}

	temporary, err := os.CreateTemp(filepath.Dir(path), ".ofiles-macros-*")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), path)
}

// RecordMacro creates a new macro or updates an existing one.
func (ms *MacroStore) RecordMacro(name string, commands []string, description string) error {
	if name == "" {
		return fmt.Errorf("macro name cannot be empty")
	}
	if len(commands) == 0 {
		return fmt.Errorf("macro must have at least one command")
	}
	previous, existed := ms.Macros[name]

	now := time.Now().Unix()
	macro := &Macro{
		Name:        name,
		Commands:    append([]string(nil), commands...),
		CreatedAt:   now,
		UpdatedAt:   now,
		Description: description,
		UsageCount:  0,
	}

	if existed {
		// Update existing macro but keep original creation time
		macro.CreatedAt = previous.CreatedAt
		macro.UsageCount = previous.UsageCount
	}

	ms.Macros[name] = macro
	if err := ms.Save(); err != nil {
		if existed {
			ms.Macros[name] = previous
		} else {
			delete(ms.Macros, name)
		}
		return err
	}
	return nil
}

// PlayMacro returns the commands in a macro to be executed.
func (ms *MacroStore) PlayMacro(name string) ([]string, error) {
	macro, ok := ms.Macros[name]
	if !ok {
		return nil, fmt.Errorf("macro not found: %s", name)
	}

	// Increment usage count
	macro.UsageCount++
	macro.UpdatedAt = time.Now().Unix()
	_ = ms.Save() // Best effort

	return macro.Commands, nil
}

// DeleteMacro removes a macro.
func (ms *MacroStore) DeleteMacro(name string) error {
	macro, ok := ms.Macros[name]
	if !ok {
		return fmt.Errorf("macro not found: %s", name)
	}
	for _, workflow := range ms.Workflows {
		for _, referenced := range workflow.Macros {
			if referenced == name {
				return fmt.Errorf("macro %q is used by workflow %q", name, workflow.Name)
			}
		}
	}
	delete(ms.Macros, name)
	if err := ms.Save(); err != nil {
		ms.Macros[name] = macro
		return err
	}
	return nil
}

// ListMacros returns all macro names and their descriptions.
func (ms *MacroStore) ListMacros() []*Macro {
	var result []*Macro
	for _, macro := range ms.Macros {
		result = append(result, macro)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

// DefineWorkflow creates a new workflow.
func (ms *MacroStore) DefineWorkflow(name, description string, macroNames, commands []string) error {
	if name == "" {
		return fmt.Errorf("workflow name cannot be empty")
	}
	if len(macroNames) == 0 && len(commands) == 0 {
		return fmt.Errorf("workflow must reference macros or contain commands")
	}

	// Validate referenced macros exist
	for _, macroName := range macroNames {
		if _, ok := ms.Macros[macroName]; !ok {
			return fmt.Errorf("macro not found: %s", macroName)
		}
	}

	now := time.Now().Unix()
	workflow := &Workflow{
		Name:        name,
		Description: description,
		Macros:      append([]string(nil), macroNames...),
		Commands:    append([]string(nil), commands...),
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if existing, ok := ms.Workflows[name]; ok {
		workflow.CreatedAt = existing.CreatedAt
	}

	previous, existed := ms.Workflows[name]
	ms.Workflows[name] = workflow
	if err := ms.Save(); err != nil {
		if existed {
			ms.Workflows[name] = previous
		} else {
			delete(ms.Workflows, name)
		}
		return err
	}
	return nil
}

// ExecuteWorkflow expands a workflow into its constituent commands.
func (ms *MacroStore) ExecuteWorkflow(name string) ([]string, error) {
	workflow, ok := ms.Workflows[name]
	if !ok {
		return nil, fmt.Errorf("workflow not found: %s", name)
	}

	var result []string

	// Add macro commands
	for _, macroName := range workflow.Macros {
		macro, ok := ms.Macros[macroName]
		if !ok {
			return nil, fmt.Errorf("workflow %q references missing macro %q", name, macroName)
		}
		result = append(result, macro.Commands...)
	}

	// Add inline commands
	result = append(result, workflow.Commands...)

	workflow.UpdatedAt = time.Now().Unix()
	_ = ms.Save() // Best effort

	return result, nil
}

// DeleteWorkflow removes a workflow.
func (ms *MacroStore) DeleteWorkflow(name string) error {
	workflow, ok := ms.Workflows[name]
	if !ok {
		return fmt.Errorf("workflow not found: %s", name)
	}
	delete(ms.Workflows, name)
	if err := ms.Save(); err != nil {
		ms.Workflows[name] = workflow
		return err
	}
	return nil
}

// ListWorkflows returns all workflows.
func (ms *MacroStore) ListWorkflows() []*Workflow {
	var result []*Workflow
	for _, workflow := range ms.Workflows {
		result = append(result, workflow)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
