package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/install"
)

type moduleScaffold struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type presetScaffold struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Modules     []string `json:"modules"`
}

func resolveUserContentRoot(options Options, explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	paths, err := install.ResolvePaths(options.Env, "")
	if err != nil {
		return "", err
	}
	return paths.UserDir, nil
}

func writeNewFile(path string, data []byte) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("path already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func runInit(args []string, options Options) error {
	parsed, err := parseFlags(args, map[string]flagType{
		"description": flagString, "modules": flagString, "user-dir": flagString, "help": flagBoolean,
	})
	if err != nil {
		return err
	}
	if boolFlag(parsed.flags, "help") {
		printHelp(options.Stdout, initHelp)
		return nil
	}
	if len(parsed.positionals) != 2 {
		return fmt.Errorf("usage: opencode-kit init <module|preset> <id> [options]")
	}
	kind := parsed.positionals[0]
	id := parsed.positionals[1]
	if err := assets.ValidateID(id, kind); err != nil {
		return err
	}
	root, err := resolveUserContentRoot(options, stringFlag(parsed.flags, "user-dir"))
	if err != nil {
		return err
	}
	description := stringFlag(parsed.flags, "description")
	switch kind {
	case "module":
		if description == "" {
			description = fmt.Sprintf("Custom module %s.", id)
		}
		data, err := json.MarshalIndent(moduleScaffold{Name: id, Description: description}, "", "  ")
		if err != nil {
			return err
		}
		target := filepath.Join(root, "modules", id, "module.json")
		if err := writeNewFile(target, append(data, '\n')); err != nil {
			return err
		}
		fmt.Fprintf(options.Stdout, "Created module %s\n", target)
		return nil
	case "preset":
		modulesRaw := stringFlag(parsed.flags, "modules")
		if strings.TrimSpace(modulesRaw) == "" {
			return fmt.Errorf("init preset requires --modules with at least one module ID")
		}
		if description == "" {
			description = fmt.Sprintf("Custom preset %s.", id)
		}
		var moduleIDs []string
		seen := map[string]bool{}
		userFS, err := install.ResolveUserFS(options.Assets, options.Env, stringFlag(parsed.flags, "user-dir"))
		if err != nil {
			// Explicit user dirs may not exist yet; built-ins are still available.
			if _, statErr := os.Stat(filepath.Join(root, "modules")); !errors.Is(statErr, os.ErrNotExist) {
				return err
			}
			userFS = options.Assets
		}
		for _, raw := range strings.Split(modulesRaw, ",") {
			moduleID := strings.TrimSpace(raw)
			if moduleID == "" {
				continue
			}
			if seen[moduleID] {
				return fmt.Errorf("duplicate module in preset: %s", moduleID)
			}
			if _, err := assets.LoadModuleManifest(userFS, moduleID); err != nil {
				return err
			}
			seen[moduleID] = true
			moduleIDs = append(moduleIDs, moduleID)
		}
		if len(moduleIDs) == 0 {
			return fmt.Errorf("init preset requires --modules with at least one module ID")
		}
		data, err := json.MarshalIndent(presetScaffold{Name: id, Description: description, Modules: moduleIDs}, "", "  ")
		if err != nil {
			return err
		}
		target := filepath.Join(root, "presets", id+".json")
		if err := writeNewFile(target, append(data, '\n')); err != nil {
			return err
		}
		fmt.Fprintf(options.Stdout, "Created preset %s\n", target)
		return nil
	default:
		return fmt.Errorf("unknown init type %q: use module or preset", kind)
	}
}
