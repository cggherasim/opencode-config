package validate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cggherasim/opencode-kit/internal/schema"
)

func writeValidateFile(t *testing.T, root, relative, content string) string {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestValidateConfigFile(t *testing.T) {
	dir := t.TempDir()
	valid := writeValidateFile(t, dir, "config.jsonc", "{\n\t// comment\n\t\"model\": \"x\",\n}\n")
	result, err := Validate(valid, nil)
	if err != nil || !result.OK || result.Kind != "file" || result.ConfigPath != valid {
		t.Fatalf("unexpected valid result: %#v %v", result, err)
	}

	invalid := writeValidateFile(t, dir, "invalid.json", "{ invalid")
	result, err = Validate(invalid, nil)
	if err != nil || result.OK || len(result.Errors) == 0 {
		t.Fatalf("unexpected invalid result: %#v %v", result, err)
	}

	schemaDoc := &schema.LoadedSchema{
		URL:       "https://opencode-kit.invalid/schema.json",
		Doc:       map[string]any{"type": "object", "required": []any{"model"}},
		Externals: map[string]any{},
	}
	missing := writeValidateFile(t, dir, "missing.json", `{"other": true}`)
	result, err = Validate(missing, schemaDoc)
	if err != nil || result.OK || len(result.Errors) == 0 {
		t.Fatalf("expected schema failure: %#v %v", result, err)
	}
	result, err = Validate(valid, schemaDoc)
	if err != nil || !result.OK {
		t.Fatalf("expected schema success: %#v %v", result, err)
	}
}

func TestValidateDirectoryTree(t *testing.T) {
	root := t.TempDir()
	writeValidateFile(t, root, "opencode.json", `{"model":"x"}`)
	writeValidateFile(t, root, "AGENTS.md", "instructions")
	writeValidateFile(t, root, "commands/example.md", "command")

	result, err := Validate(root, nil)
	if err != nil || !result.OK || result.Kind != "directory" {
		t.Fatalf("unexpected tree result: %#v %v", result, err)
	}

	writeValidateFile(t, root, "unexpected.txt", "bad")
	result, err = Validate(root, nil)
	if err != nil || result.OK || !containsError(result.Errors, "unsupported top-level entry") {
		t.Fatalf("expected unsupported entry error: %#v %v", result, err)
	}

	unexpectedRoot := t.TempDir()
	writeValidateFile(t, unexpectedRoot, "opencode.json", `{}`)
	if err := os.Symlink(filepath.Join(unexpectedRoot, "opencode.json"), filepath.Join(unexpectedRoot, "AGENTS.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	result, err = Validate(unexpectedRoot, nil)
	if err != nil || result.OK || !containsError(result.Errors, "symlinks are not allowed") {
		t.Fatalf("expected symlink error: %#v %v", result, err)
	}

	missingRoot := t.TempDir()
	result, err = Validate(missingRoot, nil)
	if err != nil || result.OK || !containsError(result.Errors, "missing opencode.json") {
		t.Fatalf("expected missing config error: %#v %v", result, err)
	}
}

func containsError(errors []string, fragment string) bool {
	for _, item := range errors {
		if strings.Contains(item, fragment) {
			return true
		}
	}
	return false
}
