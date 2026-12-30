package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/assets"
)

func resolveAssetLayer(base fs.FS, env Env, explicitDir string) (fs.FS, string, error) {
	if base == nil {
		return nil, "", fmt.Errorf("assets filesystem is required")
	}
	paths, err := ResolvePaths(env, "")
	if err != nil {
		return nil, "", err
	}
	root := paths.UserAssetsDir
	saved := ""
	if explicitDir != "" {
		abs, err := filepath.Abs(explicitDir)
		if err != nil {
			return nil, "", err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, "", fmt.Errorf("assets directory %s: %w", abs, err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("assets path is not a directory: %s", abs)
		}
		root = abs
		saved = abs
	} else {
		info, err := os.Stat(root)
		if errors.Is(err, os.ErrNotExist) {
			return base, "", nil
		}
		if err != nil {
			return nil, "", fmt.Errorf("assets directory %s: %w", root, err)
		}
		if !info.IsDir() {
			return nil, "", fmt.Errorf("assets path is not a directory: %s", root)
		}
	}
	return assets.NewLayeredFS(base, os.DirFS(root)), saved, nil
}

// ResolveAssetsFS layers user assets over the base filesystem. When explicitDir
// is empty, the default XDG config directory is used if it exists.
func ResolveAssetsFS(base fs.FS, env Env, explicitDir string) (fs.FS, error) {
	resolved, _, err := resolveAssetLayer(base, env, explicitDir)
	return resolved, err
}

// ResolveOverlayPaths converts overlay paths to stable absolute paths.
func ResolveOverlayPaths(overlays []string) ([]string, error) {
	if len(overlays) == 0 {
		return nil, nil
	}
	resolved := make([]string, 0, len(overlays))
	for _, overlay := range overlays {
		if strings.TrimSpace(overlay) == "" {
			return nil, fmt.Errorf("overlay path is empty")
		}
		abs, err := filepath.Abs(overlay)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, abs)
	}
	return resolved, nil
}
