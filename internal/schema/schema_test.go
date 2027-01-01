package schema

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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

func TestValidateErrors(t *testing.T) {
	if _, _, err := Validate(map[string]any{}, nil); err == nil {
		t.Fatal("expected schema-required error")
	}
	if _, _, err := Validate(map[string]any{}, &LoadedSchema{
		URL: "https://opencode-kit.invalid/schema.json",
		Doc: map[string]any{"type": 123},
	}); err == nil {
		t.Fatal("expected invalid schema error")
	}
	loaded := &LoadedSchema{
		URL: "https://opencode-kit.invalid/schema.json",
		Doc: map[string]any{
			"type":        "object",
			"description": "uses a regexp",
			"properties": map[string]any{
				"model": map[string]any{"type": "string", "pattern": "^[a-z]+$"},
			},
		},
	}
	valid, errors, err := Validate(map[string]any{"model": "abc"}, loaded)
	if err != nil || !valid || len(errors) != 0 {
		t.Fatalf("expected regexp valid: %v %v %v", valid, errors, err)
	}
	valid, errors, err = Validate(map[string]any{"model": "123"}, loaded)
	if err != nil || valid || len(errors) == 0 {
		t.Fatalf("expected regexp invalid: %v %v %v", valid, errors, err)
	}
}

func TestLoadLocalSchema(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "schema.json")
	if err := os.WriteFile(file, []byte(`{
		// JSONC schema fixture
		"type": "object",
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.Doc.(map[string]any); !ok {
		t.Fatalf("unexpected schema doc: %#v", loaded.Doc)
	}
	uriLoaded, err := Load("file:///" + strings.TrimPrefix(filepath.ToSlash(file), "/"))
	if err != nil {
		t.Fatal(err)
	}
	if uriLoaded.URL == "" {
		t.Fatal("expected file URL")
	}
}

func TestLoadRemoteSchemaAndExternalRef(t *testing.T) {
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/schema.json", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "opencode-kit" {
			t.Errorf("unexpected user agent: %q", r.Header.Get("User-Agent"))
		}
		fmt.Fprintf(w, `{"$id":%q,"type":"object","properties":{"model":{"$ref":"/model.json"}}}`, server.URL+"/schema.json")
	})
	mux.HandleFunc("/model.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"type":"string"}`)
	})
	server = httptest.NewServer(mux)
	defer server.Close()

	loaded, err := Load(server.URL + "/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Externals) != 1 {
		t.Fatalf("external schemas = %d, want 1", len(loaded.Externals))
	}
	valid, errors, err := Validate(map[string]any{"model": "deepseek"}, loaded)
	if err != nil || !valid || len(errors) != 0 {
		t.Fatalf("expected valid: %v %v %v", valid, errors, err)
	}
	valid, errors, err = Validate(map[string]any{"model": 42}, loaded)
	if err != nil || valid || len(errors) == 0 {
		t.Fatalf("expected invalid: %v %v %v", valid, errors, err)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		if _, err := Load(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatal("expected missing file error")
		}
	})

	t.Run("invalid source URL", func(t *testing.T) {
		if _, err := Load("://bad"); err == nil {
			t.Fatal("expected invalid URL error")
		}
	})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/status":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		case "/invalid":
			_, _ = io.WriteString(w, `{not json`)
		case "/broken-ref":
			_, _ = io.WriteString(w, `{"$ref":"/missing.json"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	for _, path := range []string{"/status", "/invalid", "/broken-ref"} {
		t.Run(strings.TrimPrefix(path, "/"), func(t *testing.T) {
			if _, err := Load(server.URL + path); err == nil {
				t.Fatal("expected load error")
			}
		})
	}
}
