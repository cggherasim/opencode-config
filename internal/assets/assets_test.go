package assets

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func testAssets(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS(repoRoot(t))
}

func TestListProfiles(t *testing.T) {
	profiles, err := ListProfiles(testAssets(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 2 || profiles[0].Name != "default" || profiles[1].Name != "maintainer" {
		t.Fatalf("unexpected profiles: %#v", profiles)
	}
	if profiles[1].Extends != "default" {
		t.Fatalf("maintainer should extend default: %#v", profiles[1])
	}
	joined := strings.Join(profiles[1].Components, ",")
	if !strings.Contains(joined, "model-go-deepseek") || !strings.Contains(joined, "workflow-commands") {
		t.Fatalf("missing maintainer components: %v", profiles[1].Components)
	}
}

func TestDefaultProfile(t *testing.T) {
	resolved, err := ResolveProfile(testAssets(t), "default")
	if err != nil {
		t.Fatal(err)
	}
	expected := []string{"safety", "agents", "skills-overrides"}
	if !reflect.DeepEqual(resolved.Components, expected) {
		t.Fatalf("components = %v, want %v", resolved.Components, expected)
	}
	if _, exists := resolved.Config["model"]; exists {
		t.Fatal("default profile must not set a model")
	}
	agents, _ := resolved.Config["agents"].(map[string]any)
	for name, raw := range agents {
		agent, _ := raw.(map[string]any)
		if _, exists := agent["model"]; exists {
			t.Fatalf("agent %s has a provider-specific model", name)
		}
	}
	if _, exists := agents["title"]; exists {
		t.Fatal("default profile should not define title model")
	}
	for _, path := range []string{
		"AGENTS.md",
		"agents/code-reviewer.md",
		"agents/security-reviewer.md",
		"skills/brainstorming/SKILL.md",
	} {
		if _, ok := resolved.Files[path]; !ok {
			t.Fatalf("missing resolved file: %s", path)
		}
	}
	entries := TopLevelEntries(resolved)
	if !reflect.DeepEqual(entries, []string{"opencode.json", "AGENTS.md", "agents", "skills"}) {
		t.Fatalf("unexpected top-level entries: %v", entries)
	}
}

func TestMaintainerProfileMatchesReferenceConfig(t *testing.T) {
	resolved, err := ResolveProfile(testAssets(t), "maintainer")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resolved.ProfileChain, []string{"default", "maintainer"}) {
		t.Fatalf("profile chain = %v", resolved.ProfileChain)
	}
	configData, err := json.Marshal(resolved.Config)
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]any
	if err := json.Unmarshal(configData, &actual); err != nil {
		t.Fatal(err)
	}
	fixtureData, err := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "maintainer-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("maintainer resolved config does not match reference fixture")
	}
	for _, path := range []string{
		"commands/commit.md",
		"commands/security-review.md",
		"commands/threat-model.md",
	} {
		if _, ok := resolved.Files[path]; !ok {
			t.Fatalf("missing command file: %s", path)
		}
	}
	entries := TopLevelEntries(resolved)
	wantEntries := []string{"opencode.json", "AGENTS.md", "agents", "skills", "commands"}
	if !reflect.DeepEqual(entries, wantEntries) {
		t.Fatalf("entries = %v, want %v", entries, wantEntries)
	}
}

func writeFile(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOverlaysAndJSONC(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "components/base/component.json", `{"name":"base","description":"base"}`)
	writeFile(t, root, "components/base/config.jsonc", `{
		// base config
		"a": 1,
		"nested": {"x": 1, "y": 2},
		"list": [1, 2],
		"remove": "yes",
	}`)
	writeFile(t, root, "components/base/files/AGENTS.md", "base instructions")
	writeFile(t, root, "components/base/files/commands/a.md", "base command")
	writeFile(t, root, "components/overlay/component.json", `{"name":"overlay","description":"overlay"}`)
	writeFile(t, root, "components/overlay/config.json", `{"nested":{"y":3,"z":4},"list":[9],"remove":null}`)
	writeFile(t, root, "components/overlay/files/AGENTS.md", "overlay instructions")
	writeFile(t, root, "components/overlay/files/skills/demo/SKILL.md", "demo")
	writeFile(t, root, "profiles/parent/profile.json", `{"name":"parent","components":["base","overlay"]}`)
	writeFile(t, root, "profiles/child/profile.json", `{"name":"child","extends":"parent"}`)
	writeFile(t, root, "profiles/child/config.jsonc", `{
		// profile overlay
		"nested": {"z": 5},
		"child": true,
	}`)
	writeFile(t, root, "profiles/child/files/commands/b.md", "child command")

	resolved, err := ResolveProfile(os.DirFS(root), "child")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"a":      json.Number("1"),
		"nested": map[string]any{"x": json.Number("1"), "y": json.Number("3"), "z": json.Number("5")},
		"list":   []any{json.Number("9")},
		"child":  true,
	}
	if !reflect.DeepEqual(resolved.Config, expected) {
		t.Fatalf("config = %#v, want %#v", resolved.Config, expected)
	}
	if string(resolved.Files["AGENTS.md"].Data) != "overlay instructions" {
		t.Fatal("file overlay did not win")
	}
	if _, ok := resolved.Files["commands/a.md"]; !ok {
		t.Fatal("base command missing")
	}
	if string(resolved.Files["commands/b.md"].Data) != "child command" {
		t.Fatal("profile command missing")
	}
	if string(resolved.Files["skills/demo/SKILL.md"].Data) != "demo" {
		t.Fatal("skill file missing")
	}
}

func TestInvalidProfiles(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "profiles/a/profile.json", `{"name":"a","extends":"b"}`)
	writeFile(t, root, "profiles/b/profile.json", `{"name":"b","extends":"a"}`)
	if _, err := ResolveProfile(os.DirFS(root), "a"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "cycle") {
		t.Fatalf("expected cycle error, got %v", err)
	}

	writeFile(t, root, "profiles/missing/profile.json", `{"name":"missing","components":["does-not-exist"]}`)
	if _, err := ResolveProfile(os.DirFS(root), "missing"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "component not found") {
		t.Fatalf("expected missing component error, got %v", err)
	}

	writeFile(t, root, "components/bad-root/component.json", `{"name":"bad-root","description":"bad"}`)
	writeFile(t, root, "components/bad-root/files/README.md", "not allowed")
	writeFile(t, root, "profiles/bad/profile.json", `{"name":"bad","components":["bad-root"]}`)
	if _, err := ResolveProfile(os.DirFS(root), "bad"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported top-level entry") {
		t.Fatalf("expected root allowlist error, got %v", err)
	}

	writeFile(t, root, "components/wrong/component.json", `{"name":"other","description":"mismatch"}`)
	writeFile(t, root, "profiles/uses-wrong/profile.json", `{"name":"uses-wrong","components":["wrong"]}`)
	if _, err := ResolveProfile(os.DirFS(root), "uses-wrong"); err == nil || !strings.Contains(err.Error(), "match") {
		t.Fatalf("expected name mismatch error, got %v", err)
	}

	writeFile(t, root, "profiles/bad-meta/profile.json", `{"name":"bad-meta","unknown":true}`)
	if _, err := ResolveProfile(os.DirFS(root), "bad-meta"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown key") {
		t.Fatalf("expected unknown key error, got %v", err)
	}
}

func TestSymlinksRejected(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "components/linked/component.json", `{"name":"linked","description":"linked"}`)
	if err := os.MkdirAll(filepath.Join(root, "components", "linked", "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/hosts", filepath.Join(root, "components", "linked", "files", "AGENTS.md")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	writeFile(t, root, "profiles/linked/profile.json", `{"name":"linked","components":["linked"]}`)
	if _, err := ResolveProfile(os.DirFS(root), "linked"); err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func TestLayeredAssetsAndOverrides(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "components/custom/component.json", `{"name":"custom","description":"custom component"}`)
	writeFile(t, root, "components/custom/config.json", `{"custom":{"enabled":true}}`)
	writeFile(t, root, "components/custom/files/commands/custom.md", "custom command")
	writeFile(t, root, "profiles/custom/profile.json", `{"name":"custom","extends":"default","components":["custom"]}`)
	writeFile(t, root, "components/safety/component.json", `{"name":"safety","description":"overridden safety"}`)
	writeFile(t, root, "components/safety/files/AGENTS.md", "overridden agents")

	layered := NewLayeredFS(testAssets(t), os.DirFS(root))
	profiles, err := ListProfiles(layered)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		names = append(names, profile.Name)
	}
	if !reflect.DeepEqual(names, []string{"custom", "default", "maintainer"}) {
		t.Fatalf("profiles = %v", names)
	}

	custom, err := ResolveProfile(layered, "custom")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(custom.ProfileChain, []string{"default", "custom"}) {
		t.Fatalf("profile chain = %v", custom.ProfileChain)
	}
	if custom.Config["custom"] == nil {
		t.Fatal("custom component config was not merged")
	}
	if string(custom.Files["commands/custom.md"].Data) != "custom command" {
		t.Fatal("custom component file missing")
	}

	defaultProfile, err := ResolveProfile(layered, "default")
	if err != nil {
		t.Fatal(err)
	}
	if string(defaultProfile.Files["AGENTS.md"].Data) != "overridden agents" {
		t.Fatalf("user component did not replace built-in component: %q", defaultProfile.Files["AGENTS.md"].Data)
	}
}

func TestApplyConfigOverlays(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.jsonc")
	second := filepath.Join(dir, "second.json")
	if err := os.WriteFile(first, []byte(`{
		// local override
		"model": "first",
		"overlay": {"a": 1},
		"nullify": null,
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte(`{"model":"second","overlay":{"b":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveProfile(testAssets(t), "default")
	if err != nil {
		t.Fatal(err)
	}
	overlaid, err := ApplyConfigOverlays(resolved, []string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if overlaid.Config["model"] != "second" {
		t.Fatalf("model = %#v", overlaid.Config["model"])
	}
	overlay, ok := overlaid.Config["overlay"].(map[string]any)
	if !ok || overlay["a"] == nil || overlay["b"] == nil {
		t.Fatalf("unexpected overlay config: %#v", overlaid.Config["overlay"])
	}
	if _, exists := overlaid.Config["nullify"]; exists {
		t.Fatal("null overlay value did not delete key")
	}

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`[1,2,3]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyConfigOverlays(resolved, []string{bad}); err == nil {
		t.Fatal("expected non-object overlay error")
	}
	if _, err := ApplyConfigOverlays(resolved, []string{dir}); err == nil {
		t.Fatal("expected directory overlay error")
	}
	if _, err := ApplyConfigOverlays(resolved, []string{filepath.Join(dir, "missing.json")}); err == nil {
		t.Fatal("expected missing overlay error")
	}
}
