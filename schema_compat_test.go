package opencodekit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/jsonc"
	"github.com/cggherasim/opencode-kit/internal/schema"
)

func loadSnapshotSchema(t *testing.T) *schema.LoadedSchema {
	t.Helper()
	read := func(name string) any {
		t.Helper()
		path := filepath.Join("testdata", "schemas", name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		value, err := jsonc.Parse(data, path)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	config := read("opencode-config.json")
	models := read("models-dev.json")
	return &schema.LoadedSchema{
		URL: "https://opencode.ai/config.json",
		Doc: config,
		Externals: map[string]any{
			"https://models.dev/model-schema.json": models,
		},
	}
}

func TestBuiltInPresetsMatchOpenCodeSchema(t *testing.T) {
	fsys := os.DirFS(".")
	presets, err := assets.ListPresets(fsys)
	if err != nil {
		t.Fatal(err)
	}
	loaded := loadSnapshotSchema(t)
	for _, preset := range presets {
		t.Run(preset.Name, func(t *testing.T) {
			moduleIDs, err := assets.ResolveNames(fsys, []string{preset.Name})
			if err != nil {
				t.Fatal(err)
			}
			resolved, err := assets.ResolveModules(fsys, moduleIDs)
			if err != nil {
				t.Fatal(err)
			}
			valid, errors, err := schema.Validate(resolved.Config, loaded)
			if err != nil {
				t.Fatal(err)
			}
			if !valid {
				t.Fatalf("preset %s does not match OpenCode schema:\n%v", preset.Name, errors)
			}
		})
	}
}
