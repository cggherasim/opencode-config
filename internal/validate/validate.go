package validate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/jsonc"
	"github.com/cggherasim/opencode-kit/internal/schema"
)

type Result struct {
	Path       string   `json:"path"`
	Kind       string   `json:"kind"`
	OK         bool     `json:"ok"`
	ConfigPath string   `json:"configPath,omitempty"`
	Errors     []string `json:"errors,omitempty"`
}

var allowedTopLevel = func() map[string]bool {
	allowed := make(map[string]bool, len(assets.ManagedEntries))
	for _, entry := range assets.ManagedEntries {
		allowed[entry] = true
	}
	return allowed
}()

func appendSchemaValidation(result *Result, config any, loaded *schema.LoadedSchema) {
	if loaded == nil || config == nil {
		return
	}
	valid, schemaErrors, err := schema.Validate(config, loaded)
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return
	}
	if !valid {
		result.Errors = append(result.Errors, schemaErrors...)
	}
}

// Validate checks a JSON/JSONC config file or a rendered configuration tree.
func Validate(target string, loaded *schema.LoadedSchema) (Result, error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return Result{}, err
	}
	result := Result{Path: abs, Errors: []string{}}

	if info.IsDir() {
		result.Kind = "directory"
		result.ConfigPath = filepath.Join(abs, "opencode.json")
		validateTree(&result, abs, loaded)
	} else if info.Mode().IsRegular() {
		result.Kind = "file"
		result.ConfigPath = abs
		validateConfigFile(&result, abs, loaded)
	} else {
		return Result{}, fmt.Errorf("unsupported path type: %s", abs)
	}

	result.OK = len(result.Errors) == 0
	return result, nil
}

func validateConfigFile(result *Result, configPath string, loaded *schema.LoadedSchema) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return
	}
	config, err := jsonc.ParseObject(data, configPath)
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		return
	}
	appendSchemaValidation(result, config, loaded)
}

func validateTree(result *Result, root string, loaded *schema.LoadedSchema) {
	configPath := filepath.Join(root, "opencode.json")
	configFound := false
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			result.Errors = append(result.Errors, walkErr.Error())
			return nil
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			result.Errors = append(result.Errors, err.Error())
			return nil
		}
		display := filepath.ToSlash(relative)
		if entry.Type()&os.ModeSymlink != 0 {
			result.Errors = append(result.Errors, fmt.Sprintf("symlinks are not allowed: %s", display))
			return nil
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			result.Errors = append(result.Errors, fmt.Sprintf("unsupported file type: %s", display))
			return nil
		}
		if !strings.Contains(display, "/") && !allowedTopLevel[display] {
			result.Errors = append(result.Errors, fmt.Sprintf("unsupported top-level entry: %s", display))
			return nil
		}
		if display == "opencode.json" {
			if entry.IsDir() {
				result.Errors = append(result.Errors, "opencode.json must be a regular file")
				return nil
			}
			configFound = true
		}
		return nil
	})
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
	}
	if !configFound {
		if _, statErr := os.Stat(configPath); errors.Is(statErr, os.ErrNotExist) {
			result.Errors = append(result.Errors, "missing opencode.json")
		}
		return
	}
	validateConfigFile(result, configPath, loaded)
}
