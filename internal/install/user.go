package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cggherasim/opencode-kit/internal/assets"
)

func resolveUserLayer(base fs.FS, env Env, explicitDir string) (fs.FS, string, error) {
	if base == nil {
		return nil, "", fmt.Errorf("assets filesystem is required")
	}
	paths, err := ResolvePaths(env, "")
	if err != nil {
		return nil, "", err
	}
	root := paths.UserDir
	saved := ""
	if explicitDir != "" {
		abs, err := filepath.Abs(explicitDir)
		if err != nil {
			return nil, "", err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, "", fmt.Errorf("user directory %s: %w", abs, err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("user directory is not a directory: %s", abs)
		}
		root = abs
		saved = abs
	} else {
		info, err := os.Stat(root)
		if errors.Is(err, os.ErrNotExist) {
			return base, "", nil
		}
		if err != nil {
			return nil, "", fmt.Errorf("user directory %s: %w", root, err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("user directory is not a directory: %s", root)
		}
	}
	return assets.NewLayeredFS(base, os.DirFS(root)), saved, nil
}

// ResolveUserFS layers user modules and presets over the base filesystem. When
// explicitDir is empty, the default XDG config directory is used if it exists.
func ResolveUserFS(base fs.FS, env Env, explicitDir string) (fs.FS, error) {
	resolved, _, err := resolveUserLayer(base, env, explicitDir)
	return resolved, err
}
