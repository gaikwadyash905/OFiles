package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
)

const (
	commandHistoryVersion       = 1
	maxCommandHistorySize       = 2 << 20
	maxCommandHistoryEntryRunes = 4096
)

type savedCommandHistory struct {
	Version  int            `json:"version"`
	Commands []string       `json:"commands"`
	Usage    map[string]int `json:"usage,omitempty"`
}

func loadCommandHistory(path string) ([]string, error) {
	saved, err := loadSavedCommandHistory(path)
	return saved.Commands, err
}

func loadSavedCommandHistory(path string) (savedCommandHistory, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return savedCommandHistory{Version: commandHistoryVersion}, nil
	}
	if err != nil {
		return savedCommandHistory{}, fmt.Errorf("inspect command history: %w", err)
	}
	if !info.Mode().IsRegular() {
		return savedCommandHistory{}, errors.New("command history is not a regular file")
	}
	if info.Size() > maxCommandHistorySize {
		return savedCommandHistory{}, fmt.Errorf("command history exceeds %d KiB", maxCommandHistorySize/1024)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return savedCommandHistory{}, fmt.Errorf("read command history: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var saved savedCommandHistory
	if err := decoder.Decode(&saved); err != nil {
		return savedCommandHistory{}, fmt.Errorf("decode command history: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return savedCommandHistory{}, errors.New("command history contains trailing data")
	}
	if saved.Version != commandHistoryVersion {
		return savedCommandHistory{}, fmt.Errorf("unsupported command history version %d", saved.Version)
	}
	if len(saved.Commands) > maxCommandHistory {
		return savedCommandHistory{}, fmt.Errorf("command history contains more than %d entries", maxCommandHistory)
	}
	for _, command := range saved.Commands {
		if !validCommandHistoryEntry(command) {
			return savedCommandHistory{}, errors.New("command history contains an invalid entry")
		}
	}
	if len(saved.Usage) > 512 {
		return savedCommandHistory{}, errors.New("command history contains too many usage entries")
	}
	for name, count := range saved.Usage {
		if !validCommandUsageEntry(name, count) {
			return savedCommandHistory{}, errors.New("command history contains an invalid usage entry")
		}
	}
	saved.Commands = append([]string(nil), saved.Commands...)
	if saved.Usage == nil {
		saved.Usage = make(map[string]int)
	} else {
		usage := make(map[string]int, len(saved.Usage))
		for name, count := range saved.Usage {
			usage[name] = count
		}
		saved.Usage = usage
	}
	return saved, nil
}

func validCommandHistoryEntry(command string) bool {
	if strings.TrimSpace(command) == "" || len([]rune(command)) > maxCommandHistoryEntryRunes {
		return false
	}
	for _, char := range command {
		if unicode.IsControl(char) {
			return false
		}
	}
	return true
}

func validCommandUsageEntry(name string, count int) bool {
	if name == "" || len(name) > 128 || count < 1 || count > 1_000_000 {
		return false
	}
	for _, char := range name {
		if !(unicode.IsLetter(char) || unicode.IsDigit(char) || strings.ContainsRune("-_!.", char)) {
			return false
		}
	}
	return true
}

func (a *App) persistCommandHistory() {
	if a.commandHistoryPath == "" || a.commandHistoryLock == nil {
		return
	}
	usage := a.state.CommandUsageHistory
	if len(usage) > 512 {
		usage = make(map[string]int, 512)
		for name, count := range a.state.CommandUsageHistory {
			if !validCommandUsageEntry(name, count) {
				continue
			}
			usage[name] = count
			if len(usage) == 512 {
				break
			}
		}
	}
	saved := savedCommandHistory{Version: commandHistoryVersion, Commands: a.state.CommandHistory, Usage: usage}
	data, err := json.Marshal(saved)
	if err != nil {
		a.addCommandHistoryWarning(err)
		return
	}
	if len(data) > maxCommandHistorySize {
		a.addCommandHistoryWarning(fmt.Errorf("file exceeds %d KiB", maxCommandHistorySize/1024))
		return
	}
	if err := atomicWriteUndoJournal(a.commandHistoryPath, data); err != nil {
		a.addCommandHistoryWarning(err)
	}
}

func (a *App) addCommandHistoryWarning(err error) {
	warning := "command history not saved: " + err.Error()
	if !strings.Contains(a.state.Message, warning) {
		a.state.Message = strings.TrimSpace(a.state.Message + " · " + warning)
	}
}
