package config

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	maxLuaConfigSize    = 1 << 20
	maxLuaConfigEntries = 10_000
	maxLuaConfigDepth   = 32
	luaConfigTimeout    = 3 * time.Second
)

// luaConfigPath locates the executable user config beside config.json (or
// inside a config directory supplied with --config).
func luaConfigPath(configPath string) string {
	if info, err := os.Stat(configPath); err == nil && info.IsDir() {
		return filepath.Join(configPath, "init.lua")
	}
	return filepath.Join(filepath.Dir(configPath), "init.lua")
}

// applyLuaConfig executes init.lua and overlays its returned table on the
// existing JSON settings. Lua is deliberately an overlay so users can migrate
// one section at a time and keep the current split JSON configuration working.
func applyLuaConfig(cfg *Config, path string) error {
	return applyLuaFile(cfg, path, filepath.Dir(path))
}

func applyLuaFile(cfg *Config, path, moduleDir string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect Lua config %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("Lua config %q is not a regular file", path)
	}
	if info.Size() > maxLuaConfigSize {
		return fmt.Errorf("Lua config %q exceeds the %d KiB size limit", path, maxLuaConfigSize/1024)
	}

	ctx, cancel := context.WithTimeout(context.Background(), luaConfigTimeout)
	defer cancel()

	state := lua.NewState(lua.Options{CallStackSize: 256, RegistrySize: 2048, RegistryMaxSize: 8192})
	defer state.Close()
	state.SetContext(ctx)
	state.SetGlobal("print", state.NewFunction(luaConfigPrint))
	if err := prependLuaModulePaths(state, moduleDir); err != nil {
		return fmt.Errorf("prepare Lua config %q: %w", path, err)
	}

	function, err := state.LoadFile(path)
	if err != nil {
		return fmt.Errorf("load Lua config %q: %w", path, err)
	}
	if err := state.CallByParam(lua.P{Fn: function, NRet: 1, Protect: true}); err != nil {
		return fmt.Errorf("execute Lua config %q: %w", path, err)
	}

	result := state.Get(-1)
	if result.Type() != lua.LTTable {
		return fmt.Errorf("execute Lua config %q: expected the file to return a table", path)
	}
	overlay, err := luaValueToConfig(result, reflect.TypeOf(Config{}), "config", 0)
	if err != nil {
		return fmt.Errorf("read Lua config %q: %w", path, err)
	}
	patch, ok := overlay.(map[string]any)
	if !ok {
		return fmt.Errorf("read Lua config %q: root value must be a table", path)
	}
	if borderStyle, ok := patch["border_style"].(string); ok {
		if err := validateBorderStyle(borderStyle); err != nil {
			return fmt.Errorf("read Lua config %q: %w", path, err)
		}
	}

	baseJSON, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode current settings for Lua config: %w", err)
	}
	var base map[string]any
	if err := json.Unmarshal(baseJSON, &base); err != nil {
		return fmt.Errorf("decode current settings for Lua config: %w", err)
	}
	merged := mergeLuaConfig(base, patch)
	mergedJSON, err := json.Marshal(merged)
	if err != nil {
		return fmt.Errorf("encode Lua config: %w", err)
	}

	retryLimitSet := cfg.FileOps.retryLimitSet
	if fileOps, ok := patch["file_ops"].(map[string]any); ok {
		if _, set := fileOps["retry_limit"]; set {
			retryLimitSet = true
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(mergedJSON))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(cfg); err != nil {
		return fmt.Errorf("apply Lua config %q: %w", path, err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("apply Lua config %q: unexpected trailing data", path)
	}
	cfg.FileOps.retryLimitSet = retryLimitSet
	return nil
}

func luaConfigPrint(state *lua.LState) int {
	values := make([]string, state.GetTop())
	for index := 1; index <= state.GetTop(); index++ {
		values[index-1] = state.ToStringMeta(state.Get(index)).String()
	}
	fmt.Fprintln(os.Stderr, strings.Join(values, "\t"))
	return 0
}

func prependLuaModulePaths(state *lua.LState, configDir string) error {
	packageValue := state.GetGlobal("package")
	packageTable, ok := packageValue.(*lua.LTable)
	if !ok {
		return errors.New("Lua package library is unavailable")
	}
	moduleDir := filepath.ToSlash(configDir)
	pathPrefix := moduleDir + "/?.lua;" + moduleDir + "/?/init.lua;"
	existing := lua.LVAsString(state.GetField(packageTable, "path"))
	state.SetField(packageTable, "path", lua.LString(pathPrefix+existing))
	return nil
}

func luaValueToConfig(value lua.LValue, expected reflect.Type, path string, depth int) (any, error) {
	if depth > maxLuaConfigDepth {
		return nil, fmt.Errorf("%s exceeds maximum nesting depth %d", path, maxLuaConfigDepth)
	}
	switch expected.Kind() {
	case reflect.String:
		if value.Type() != lua.LTString {
			return nil, fmt.Errorf("%s must be a string", path)
		}
		return string(value.(lua.LString)), nil
	case reflect.Bool:
		if value.Type() != lua.LTBool {
			return nil, fmt.Errorf("%s must be a boolean", path)
		}
		return bool(value.(lua.LBool)), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		number, ok := value.(lua.LNumber)
		if !ok || math.IsNaN(float64(number)) || math.IsInf(float64(number), 0) {
			return nil, fmt.Errorf("%s must be a finite number", path)
		}
		return float64(number), nil
	case reflect.Struct:
		table, ok := value.(*lua.LTable)
		if !ok {
			return nil, fmt.Errorf("%s must be a table", path)
		}
		fields := jsonFields(expected)
		result := make(map[string]any)
		var valueErr error
		count := 0
		table.ForEach(func(key, item lua.LValue) {
			if valueErr != nil {
				return
			}
			fieldName, ok := key.(lua.LString)
			if !ok {
				valueErr = fmt.Errorf("%s keys must be field names", path)
				return
			}
			name := string(fieldName)
			fieldType, known := fields[name]
			if !known {
				valueErr = fmt.Errorf("%s has unknown field %q", path, name)
				return
			}
			count++
			if count > maxLuaConfigEntries {
				valueErr = fmt.Errorf("%s has more than %d entries", path, maxLuaConfigEntries)
				return
			}
			converted, err := luaValueToConfig(item, fieldType, path+"."+name, depth+1)
			if err != nil {
				valueErr = err
				return
			}
			result[name] = converted
		})
		return result, valueErr
	case reflect.Map:
		if expected.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("%s uses an unsupported map key type", path)
		}
		table, ok := value.(*lua.LTable)
		if !ok {
			return nil, fmt.Errorf("%s must be a table", path)
		}
		result := make(map[string]any)
		var valueErr error
		count := 0
		table.ForEach(func(key, item lua.LValue) {
			if valueErr != nil {
				return
			}
			stringKey, ok := key.(lua.LString)
			if !ok {
				valueErr = fmt.Errorf("%s map keys must be strings", path)
				return
			}
			count++
			if count > maxLuaConfigEntries {
				valueErr = fmt.Errorf("%s has more than %d entries", path, maxLuaConfigEntries)
				return
			}
			name := string(stringKey)
			converted, err := luaValueToConfig(item, expected.Elem(), path+"."+name, depth+1)
			if err != nil {
				valueErr = err
				return
			}
			result[name] = converted
		})
		return result, valueErr
	case reflect.Slice, reflect.Array:
		table, ok := value.(*lua.LTable)
		if !ok {
			return nil, fmt.Errorf("%s must be an array-like table", path)
		}
		items := make(map[int]lua.LValue)
		maxIndex := 0
		var valueErr error
		table.ForEach(func(key, item lua.LValue) {
			if valueErr != nil {
				return
			}
			number, ok := key.(lua.LNumber)
			index := int(number)
			if !ok || float64(number) != float64(index) || index < 1 {
				valueErr = fmt.Errorf("%s must use consecutive numeric array keys", path)
				return
			}
			if index > maxLuaConfigEntries {
				valueErr = fmt.Errorf("%s exceeds %d entries", path, maxLuaConfigEntries)
				return
			}
			items[index] = item
			if index > maxIndex {
				maxIndex = index
			}
		})
		if valueErr != nil {
			return nil, valueErr
		}
		if len(items) != maxIndex {
			return nil, fmt.Errorf("%s must not contain gaps in its array keys", path)
		}
		result := make([]any, maxIndex)
		for index := 1; index <= maxIndex; index++ {
			converted, err := luaValueToConfig(items[index], expected.Elem(), fmt.Sprintf("%s[%d]", path, index), depth+1)
			if err != nil {
				return nil, err
			}
			result[index-1] = converted
		}
		return result, nil
	default:
		return nil, fmt.Errorf("%s has unsupported configuration type %s", path, expected)
	}
}

func jsonFields(structType reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, structType.NumField())
	for index := 0; index < structType.NumField(); index++ {
		field := structType.Field(index)
		if field.PkgPath != "" {
			continue
		}
		tag := strings.Split(field.Tag.Get("json"), ",")[0]
		if tag == "-" {
			continue
		}
		if tag == "" {
			tag = field.Name
		}
		fields[tag] = field.Type
	}
	return fields
}

func mergeLuaConfig(base, overlay any) any {
	baseMap, baseIsMap := base.(map[string]any)
	overlayMap, overlayIsMap := overlay.(map[string]any)
	if !baseIsMap || !overlayIsMap {
		return overlay
	}
	for key, value := range overlayMap {
		if current, exists := baseMap[key]; exists {
			baseMap[key] = mergeLuaConfig(current, value)
		} else {
			baseMap[key] = value
		}
	}
	return baseMap
}
