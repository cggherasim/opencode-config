package schema

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateSimpleSchema(t *testing.T) {
	loaded := &LoadedSchema{
		URL: "https://opencode-kit.invalid/schema.json",
		Doc: map[string]any{
			"type":     "object",
			"required": []any{"model"},
			"properties": map[string]any{
				"model": map[string]any{"type": "string"},
			},
		},
	}
	valid, errors, err := Validate(map[string]any{"model": "x"}, loaded)
	if err != nil || !valid || len(errors) != 0 {
		t.Fatalf("expected valid: %v %v %v", valid, errors, err)
	}
	valid, errors, err = Validate(map[string]any{"model": 1}, loaded)
	if err != nil || valid || len(errors) == 0 {
		t.Fatalf("expected invalid: %v %v %v", valid, errors, err)
	}
}

func TestLoadLocalSchema(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(file, []byte(`{"type":"object"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.Doc.(map[string]any); !ok {
		t.Fatalf("unexpected schema doc: %#v", loaded.Doc)
	}
}
