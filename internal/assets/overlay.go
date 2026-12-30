package assets

import (
	"fmt"
	"os"

	"github.com/cggherasim/opencode-kit/internal/jsonc"
)

// ApplyConfigOverlays merges JSON/JSONC object fragments onto a resolved
// profile's config in order. Overlay files only affect opencode.json; file
// overrides belong in components or profiles.
func ApplyConfigOverlays(resolved ResolvedProfile, overlays []string) (ResolvedProfile, error) {
	if len(overlays) == 0 {
		return resolved, nil
	}
	config := resolved.Config
	for _, overlayPath := range overlays {
		info, err := os.Stat(overlayPath)
		if err != nil {
			return ResolvedProfile{}, fmt.Errorf("overlay %s: %w", overlayPath, err)
		}
		if info.IsDir() {
			return ResolvedProfile{}, fmt.Errorf("overlay %s is a directory; expected a JSON or JSONC file", overlayPath)
		}
		data, err := os.ReadFile(overlayPath)
		if err != nil {
			return ResolvedProfile{}, fmt.Errorf("overlay %s: %w", overlayPath, err)
		}
		fragment, err := jsonc.ParseObject(data, overlayPath)
		if err != nil {
			return ResolvedProfile{}, err
		}
		config = jsonc.MergeObjects(config, fragment)
	}
	resolved.Config = config
	return resolved, nil
}
