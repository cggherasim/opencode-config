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

func moduleNames(modules []ModuleSummary) []string {
	names := make([]string, 0, len(modules))
	for _, module := range modules {
		names = append(names, module.Name)
	}
	return names
}

func presetNames(presets []PresetSummary) []string {
	names := make([]string, 0, len(presets))
	for _, preset := range presets {
		names = append(names, preset.Name)
	}
	return names
}

func TestListModulesAndPresets(t *testing.T) {
	modules, err := ListModules(testAssets(t))
	if err != nil {
		t.Fatal(err)
	}
	expectedModules := []string{
		"agents",
		"authoring-skills",
		"aws-skills",
		"blood-skill",
		"context7-mcp",
		"formatters",
		"frontend-skills",
		"opencode-go-models",
		"playwright-mcp",
		"safety",
		"security-commands",
		"skill-overrides",
		"workflow-commands",
	}
	if !reflect.DeepEqual(moduleNames(modules), expectedModules) {
		t.Fatalf("modules = %v", moduleNames(modules))
	}
	if modules[0].Description == "" {
		t.Fatal("expected module description")
	}

	presets, err := ListPresets(testAssets(t))
	if err != nil {
		t.Fatal(err)
	}
	expectedPresets := []string{"starter", "workflow", "blood", "opencode-go", "playwright", "frontend", "aws", "authoring", "all"}
	if !reflect.DeepEqual(presetNames(presets), expectedPresets) {
		t.Fatalf("presets = %v", presetNames(presets))
	}
}

func TestAllPresetIncludesEveryBuiltInModule(t *testing.T) {
	modules, err := ListModules(testAssets(t))
	if err != nil {
		t.Fatal(err)
	}
	moduleIDs, err := ResolveNames(testAssets(t), []string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(moduleIDs) != len(modules) {
		t.Fatalf("all preset modules = %v, want all built-in modules %v", moduleIDs, moduleNames(modules))
	}
	seen := map[string]bool{}
	for _, id := range moduleIDs {
		seen[id] = true
	}
	for _, module := range modules {
		if !seen[module.Name] {
			t.Fatalf("all preset missing module %s", module.Name)
		}
	}
}

func TestStarterPreset(t *testing.T) {
	moduleIDs, err := ResolveNames(testAssets(t), []string{"starter"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(moduleIDs, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("starter modules = %v", moduleIDs)
	}
	resolved, err := ResolveModules(testAssets(t), moduleIDs)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := resolved.Config["model"]; exists {
		t.Fatal("starter must not set a model")
	}
	agents, _ := resolved.Config["agents"].(map[string]any)
	for name, raw := range agents {
		agent, _ := raw.(map[string]any)
		if _, exists := agent["model"]; exists {
			t.Fatalf("agent %s has a provider-specific model", name)
		}
	}
	for _, path := range []string{
		"AGENTS.md",
		"agents/code-reviewer.md",
		"agents/docs-writer.md",
		"agents/security-reviewer.md",
		"skills/brainstorming/SKILL.md",
		"skills/receiving-code-review/SKILL.md",
		"skills/verification-before-completion/SKILL.md",
		"skills/writing-skills/SKILL.md",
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

func TestOpenCodeGoPlaywrightAndReferenceConfig(t *testing.T) {
	opencodeGoIDs, err := ResolveNames(testAssets(t), []string{"opencode-go"})
	if err != nil {
		t.Fatal(err)
	}
	if !containsString(opencodeGoIDs, "opencode-go-models") || containsString(opencodeGoIDs, "playwright-mcp") {
		t.Fatalf("opencode-go modules = %v", opencodeGoIDs)
	}
	playwrightIDs, err := ResolveNames(testAssets(t), []string{"playwright"})
	if err != nil {
		t.Fatal(err)
	}
	if !containsString(playwrightIDs, "playwright-mcp") || containsString(playwrightIDs, "opencode-go-models") {
		t.Fatalf("playwright modules = %v", playwrightIDs)
	}

	moduleIDs, err := ResolveNames(testAssets(t), []string{"opencode-go", "playwright"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveModules(testAssets(t), moduleIDs)
	if err != nil {
		t.Fatal(err)
	}
	configData, err := json.Marshal(resolved.Config)
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]any
	if err := json.Unmarshal(configData, &actual); err != nil {
		t.Fatal(err)
	}
	fixtureData, err := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "reference-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("opencode-go + playwright resolved config does not match reference fixture")
	}
	for _, path := range []string{
		"commands/commit.md",
		"commands/debug.md",
		"commands/docs.md",
		"commands/explain.md",
		"commands/review.md",
		"commands/security-review.md",
		"commands/threat-model.md",
		"commands/verify.md",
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

func TestBloodPresetAndCombinedPresets(t *testing.T) {
	bloodIDs, err := ResolveNames(testAssets(t), []string{"blood"})
	if err != nil {
		t.Fatal(err)
	}
	expectedBlood := []string{"safety", "agents", "skill-overrides", "security-commands", "workflow-commands", "formatters", "blood-skill"}
	if !reflect.DeepEqual(bloodIDs, expectedBlood) {
		t.Fatalf("blood modules = %v", bloodIDs)
	}
	resolved, err := ResolveModules(testAssets(t), bloodIDs)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"skills/blood/SKILL.md", "commands/blood.md", "commands/commit.md"} {
		if _, ok := resolved.Files[path]; !ok {
			t.Fatalf("blood preset missing file: %s", path)
		}
	}

	combined, err := ResolveNames(testAssets(t), []string{"blood", "opencode-go", "playwright"})
	if err != nil {
		t.Fatal(err)
	}
	expectedCombined := []string{
		"safety", "agents", "skill-overrides", "security-commands", "workflow-commands",
		"formatters", "blood-skill", "opencode-go-models", "playwright-mcp",
	}
	if !reflect.DeepEqual(combined, expectedCombined) {
		t.Fatalf("combined modules = %v", combined)
	}
	if _, err := ResolveModules(testAssets(t), combined); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowContentAndAgentConsolidation(t *testing.T) {
	ids, err := ResolveNames(testAssets(t), []string{"workflow"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveModules(testAssets(t), ids)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Config["formatter"] != true {
		t.Fatalf("workflow should enable formatters: %#v", resolved.Config["formatter"])
	}
	agents, ok := resolved.Config["agents"].(map[string]any)
	if !ok {
		t.Fatalf("missing agents config: %#v", resolved.Config["agents"])
	}
	scout, _ := agents["scout"].(map[string]any)
	if scout == nil || scout["description"] == "" || scout["system"] == "" {
		t.Fatalf("scout must define description and system prompt: %#v", scout)
	}
	if _, exists := agents["code-reviewer"]; exists {
		t.Fatal("code-reviewer should be defined by its Markdown agent file only")
	}
	if _, exists := agents["security-reviewer"]; exists {
		t.Fatal("security-reviewer should be defined by its Markdown agent file only")
	}
	for _, path := range []string{
		"AGENTS.md",
		"agents/docs-writer.md",
		"commands/review.md",
		"commands/docs.md",
		"commands/explain.md",
		"commands/verify.md",
		"commands/debug.md",
	} {
		if _, ok := resolved.Files[path]; !ok {
			t.Fatalf("workflow missing %s", path)
		}
	}
	experimental, _ := resolved.Config["experimental"].(map[string]any)
	if experimental["todo"] != true {
		t.Fatalf("safety should enable experimental.todo: %#v", experimental)
	}
	watcher, _ := resolved.Config["watcher"].(map[string]any)
	ignore, _ := watcher["ignore"].([]any)
	foundRust := false
	for _, item := range ignore {
		if item == "**/target/**" {
			foundRust = true
		}
	}
	if !foundRust {
		t.Fatalf("watcher ignores missing target pattern: %#v", ignore)
	}
}

func TestCuratedSkillPresets(t *testing.T) {
	cases := []struct {
		preset   string
		module   string
		files    []string
		checkMCP string
	}{
		{
			preset: "frontend",
			module: "frontend-skills",
			files: []string{
				"skills/frontend-design/SKILL.md",
				"skills/accessibility/SKILL.md",
				"skills/web-design-guidelines/SKILL.md",
				"skills/webapp-testing/SKILL.md",
				"skills/vercel-react-best-practices/SKILL.md",
				"skills/improve-animations/SKILL.md",
			},
			checkMCP: "playwright",
		},
		{
			preset: "aws",
			module: "aws-skills",
			files: []string{
				"skills/aws-auth/SKILL.md",
				"skills/aws-cdk/SKILL.md",
				"skills/aws-iam/SKILL.md",
				"skills/aws-networking/SKILL.md",
				"skills/aws-serverless/SKILL.md",
				"skills/aws-well-architected-review/SKILL.md",
				"skills/securing-s3-buckets/SKILL.md",
			},
		},
		{
			preset: "authoring",
			module: "authoring-skills",
			files: []string{
				"skills/skill-creator/SKILL.md",
				"skills/mcp-builder/SKILL.md",
				"skills/find-skills/SKILL.md",
				"skills/stop-slop/SKILL.md",
			},
		},
	}
	for _, tc := range cases {
		ids, err := ResolveNames(testAssets(t), []string{tc.preset})
		if err != nil {
			t.Fatal(err)
		}
		if !containsString(ids, tc.module) {
			t.Fatalf("%s preset missing module %s: %v", tc.preset, tc.module, ids)
		}
		resolved, err := ResolveModules(testAssets(t), ids)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range tc.files {
			if _, ok := resolved.Files[path]; !ok {
				t.Fatalf("%s preset missing %s", tc.preset, path)
			}
		}
		if tc.checkMCP != "" {
			mcp, _ := resolved.Config["mcp"].(map[string]any)
			servers, _ := mcp["servers"].(map[string]any)
			if _, ok := servers[tc.checkMCP]; !ok {
				t.Fatalf("%s preset missing MCP server %s: %#v", tc.preset, tc.checkMCP, servers)
			}
		}
	}

	ids, err := ResolveNames(testAssets(t), []string{"workflow", "context7-mcp"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveModules(testAssets(t), ids)
	if err != nil {
		t.Fatal(err)
	}
	mcp, _ := resolved.Config["mcp"].(map[string]any)
	servers, _ := mcp["servers"].(map[string]any)
	if _, ok := servers["context7"]; !ok {
		t.Fatalf("context7-mcp missing server config: %#v", servers)
	}
}

func TestModuleJSONCAndOverlayOrder(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "modules/base/module.json", `{"name":"base","description":"base"}`)
	writeFile(t, root, "modules/base/config.jsonc", `{
		// base config
		"a": 1,
		"nested": {"x": 1, "y": 2},
		"list": [1, 2],
		"remove": "yes",
	}`)
	writeFile(t, root, "modules/base/files/AGENTS.md", "base instructions")
	writeFile(t, root, "modules/base/files/commands/a.md", "base command")
	writeFile(t, root, "modules/overlay/module.json", `{"name":"overlay","description":"overlay"}`)
	writeFile(t, root, "modules/overlay/config.json", `{"nested":{"y":3,"z":4},"list":[9],"remove":null}`)
	writeFile(t, root, "modules/overlay/files/AGENTS.md", "overlay instructions")
	writeFile(t, root, "modules/overlay/files/skills/demo/SKILL.md", "demo")

	resolved, err := ResolveModules(os.DirFS(root), []string{"base", "overlay"})
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"a":      json.Number("1"),
		"nested": map[string]any{"x": json.Number("1"), "y": json.Number("3"), "z": json.Number("4")},
		"list":   []any{json.Number("9")},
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
	if string(resolved.Files["skills/demo/SKILL.md"].Data) != "demo" {
		t.Fatal("skill file missing")
	}
}

func TestInvalidModulesAndPresets(t *testing.T) {
	if _, err := ResolveModules(testAssets(t), []string{"does-not-exist"}); err == nil || !strings.Contains(err.Error(), "module not found") {
		t.Fatalf("expected missing module error, got %v", err)
	}
	if _, err := ResolveNames(testAssets(t), []string{"does-not-exist"}); err == nil || !strings.Contains(err.Error(), "unknown module or preset") {
		t.Fatalf("expected unknown name error, got %v", err)
	}

	root := t.TempDir()
	writeFile(t, root, "modules/bad-root/module.json", `{"name":"bad-root","description":"bad"}`)
	writeFile(t, root, "modules/bad-root/files/README.md", "not allowed")
	if _, err := ResolveModules(os.DirFS(root), []string{"bad-root"}); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unsupported top-level entry") {
		t.Fatalf("expected root allowlist error, got %v", err)
	}

	writeFile(t, root, "modules/wrong/module.json", `{"name":"other","description":"mismatch"}`)
	if _, err := LoadModuleManifest(os.DirFS(root), "wrong"); err == nil || !strings.Contains(err.Error(), "match") {
		t.Fatalf("expected name mismatch error, got %v", err)
	}

	metaRoot := t.TempDir()
	writeFile(t, metaRoot, "modules/bad-meta/module.json", `{"name":"bad-meta","unknown":true}`)
	if _, err := LoadModuleManifest(os.DirFS(metaRoot), "bad-meta"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "unknown key") {
		t.Fatalf("expected unknown key error, got %v", err)
	}

	collisionRoot := t.TempDir()
	writeFile(t, collisionRoot, "modules/shared/module.json", `{"name":"shared","description":"module"}`)
	writeFile(t, collisionRoot, "presets/shared.json", `{"name":"shared","modules":["shared"]}`)
	if _, err := ResolveNames(os.DirFS(collisionRoot), []string{"shared"}); err == nil || !strings.Contains(err.Error(), "both a module and a preset") {
		t.Fatalf("expected collision error, got %v", err)
	}

	presetRoot := t.TempDir()
	writeFile(t, presetRoot, "modules/shared/module.json", `{"name":"shared","description":"module"}`)
	writeFile(t, presetRoot, "presets/empty.json", `{"name":"empty","modules":[]}`)
	if _, err := LoadPresetManifest(os.DirFS(presetRoot), "empty"); err == nil || !strings.Contains(err.Error(), "at least one module") {
		t.Fatalf("expected empty preset error, got %v", err)
	}
	writeFile(t, presetRoot, "presets/badname.json", `{"name":"other","modules":["shared"]}`)
	if _, err := LoadPresetManifest(os.DirFS(presetRoot), "badname"); err == nil || !strings.Contains(err.Error(), "match") {
		t.Fatalf("expected preset name mismatch error, got %v", err)
	}
	writeFile(t, presetRoot, "presets/badorder.json", `{"name":"badorder","order":"first","modules":["shared"]}`)
	if _, err := LoadPresetManifest(os.DirFS(presetRoot), "badorder"); err == nil || !strings.Contains(err.Error(), "integer") {
		t.Fatalf("expected invalid order error, got %v", err)
	}
}

func TestSymlinksRejected(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "modules/linked/module.json", `{"name":"linked","description":"linked"}`)
	if err := os.MkdirAll(filepath.Join(root, "modules", "linked", "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "target.txt")
	if err := os.WriteFile(target, []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "modules", "linked", "files", "AGENTS.md")); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	if _, err := ResolveModules(os.DirFS(root), []string{"linked"}); err == nil {
		t.Fatal("expected symlink rejection")
	}
}

func TestLayeredModulesAndPresets(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "modules/custom/module.json", `{"name":"custom","description":"custom module"}`)
	writeFile(t, root, "modules/custom/config.json", `{"custom":{"enabled":true}}`)
	writeFile(t, root, "modules/custom/files/commands/custom.md", "custom command")
	writeFile(t, root, "presets/custom-preset.json", `{"name":"custom-preset","description":"custom preset","modules":["custom"]}`)
	writeFile(t, root, "modules/safety/module.json", `{"name":"safety","description":"overridden safety"}`)
	writeFile(t, root, "modules/safety/files/AGENTS.md", "overridden agents")

	layered := NewLayeredFS(testAssets(t), os.DirFS(root))
	modules, err := ListModules(layered)
	if err != nil {
		t.Fatal(err)
	}
	names := moduleNames(modules)
	foundCustom := false
	for _, name := range names {
		if name == "custom" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("custom module missing from %v", names)
	}
	presets, err := ListPresets(layered)
	if err != nil {
		t.Fatal(err)
	}
	foundPreset := false
	for _, preset := range presets {
		if preset.Name == "custom-preset" && preset.Description == "custom preset" {
			foundPreset = true
		}
	}
	if !foundPreset {
		t.Fatalf("custom preset missing from %v", presetNames(presets))
	}

	moduleIDs, err := ResolveNames(layered, []string{"custom"})
	if err != nil {
		t.Fatal(err)
	}
	custom, err := ResolveModules(layered, moduleIDs)
	if err != nil {
		t.Fatal(err)
	}
	if custom.Config["custom"] == nil {
		t.Fatal("custom module config was not merged")
	}
	if string(custom.Files["commands/custom.md"].Data) != "custom command" {
		t.Fatal("custom module file missing")
	}

	starterIDs, err := ResolveNames(layered, []string{"starter"})
	if err != nil {
		t.Fatal(err)
	}
	starter, err := ResolveModules(layered, starterIDs)
	if err != nil {
		t.Fatal(err)
	}
	if string(starter.Files["AGENTS.md"].Data) != "overridden agents" {
		t.Fatalf("user module did not replace built-in module: %q", starter.Files["AGENTS.md"].Data)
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

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
