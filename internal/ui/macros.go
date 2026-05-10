package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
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

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(ms, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

// RecordMacro creates a new macro or updates an existing one.
func (ms *MacroStore) RecordMacro(name string, commands []string, description string) error {
	if name == "" {
		return fmt.Errorf("macro name cannot be empty")
	}
	if len(commands) == 0 {
		return fmt.Errorf("macro must have at least one command")
	}

	now := time.Now().Unix()
	macro := &Macro{
		Name:        name,
		Commands:    commands,
		CreatedAt:   now,
		UpdatedAt:   now,
		Description: description,
		UsageCount:  0,
	}

	if existing, ok := ms.Macros[name]; ok {
		// Update existing macro but keep original creation time
		macro.CreatedAt = existing.CreatedAt
		macro.UsageCount = existing.UsageCount
	}

	ms.Macros[name] = macro
	return ms.Save()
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
	if _, ok := ms.Macros[name]; !ok {
		return fmt.Errorf("macro not found: %s", name)
	}
	delete(ms.Macros, name)
	return ms.Save()
}

// ListMacros returns all macro names and their descriptions.
func (ms *MacroStore) ListMacros() []*Macro {
	var result []*Macro
	for _, macro := range ms.Macros {
		result = append(result, macro)
	}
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
		Macros:      macroNames,
		Commands:    commands,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if existing, ok := ms.Workflows[name]; ok {
		workflow.CreatedAt = existing.CreatedAt
	}

	ms.Workflows[name] = workflow
	return ms.Save()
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
		if macro, ok := ms.Macros[macroName]; ok {
			result = append(result, macro.Commands...)
		}
	}

	// Add inline commands
	result = append(result, workflow.Commands...)

	workflow.UpdatedAt = time.Now().Unix()
	_ = ms.Save() // Best effort

	return result, nil
}

// DeleteWorkflow removes a workflow.
func (ms *MacroStore) DeleteWorkflow(name string) error {
	if _, ok := ms.Workflows[name]; !ok {
		return fmt.Errorf("workflow not found: %s", name)
	}
	delete(ms.Workflows, name)
	return ms.Save()
}

// ListWorkflows returns all workflows.
func (ms *MacroStore) ListWorkflows() []*Workflow {
	var result []*Workflow
	for _, workflow := range ms.Workflows {
		result = append(result, workflow)
	}
	return result
}
