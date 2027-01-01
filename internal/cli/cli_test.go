package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cggherasim/opencode-kit/internal/install"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func tempEnv(t *testing.T) (string, install.Env) {
	t.Helper()
	root := t.TempDir()
	env := install.EnvFromOS()
	env["HOME"] = filepath.Join(root, "home")
	env["XDG_CONFIG_HOME"] = filepath.Join(root, "config")
	env["XDG_DATA_HOME"] = filepath.Join(root, "data")
	env["XDG_STATE_HOME"] = filepath.Join(root, "state")
	emptyBin := filepath.Join(root, "empty-bin")
	if err := os.MkdirAll(env["HOME"], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	env["PATH"] = emptyBin
	return root, env
}

func runCLI(t *testing.T, args []string, env install.Env, assets fs.FS) (int, string, string) {
	t.Helper()
	return runCLIWithInput(t, args, env, assets, "")
}

func runCLIWithInput(t *testing.T, args []string, env install.Env, assets fs.FS, input string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, Options{
		Assets:  assets,
		Version: "0.1.0",
		Env:     env,
		Stdin:   strings.NewReader(input),
		Stdout:  &stdout,
		Stderr:  &stderr,
	})
	return code, stdout.String(), stderr.String()
}

func writeCLIFile(t *testing.T, root, relative, content string) string {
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

func TestHelpVersionModulesPresetsAndBuild(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	if code, _, _ := runCLI(t, []string{"--help"}, env, assets); code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	if code, out, _ := runCLI(t, []string{"--version"}, env, assets); code != 0 || strings.TrimSpace(out) != "0.1.0" {
		t.Fatalf("version output = %q", out)
	}
	code, out, _ := runCLI(t, []string{"modules", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("modules exit = %d", code)
	}
	var modules []map[string]any
	if err := json.Unmarshal([]byte(out), &modules); err != nil {
		t.Fatal(err)
	}
	if len(modules) != 13 || modules[0]["name"] != "agents" || modules[1]["name"] != "authoring-skills" {
		t.Fatalf("unexpected modules: %#v", modules)
	}
	code, out, _ = runCLI(t, []string{"presets", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("presets exit = %d", code)
	}
	var presets []map[string]any
	if err := json.Unmarshal([]byte(out), &presets); err != nil {
		t.Fatal(err)
	}
	if len(presets) != 9 || presets[0]["name"] != "starter" || presets[1]["name"] != "workflow" || presets[5]["name"] != "frontend" || presets[8]["name"] != "all" {
		t.Fatalf("unexpected presets: %#v", presets)
	}

	code, out, _ = runCLI(t, []string{"build", "opencode-go", "playwright"}, env, assets)
	if code != 0 {
		t.Fatalf("build opencode-go playwright exit = %d", code)
	}
	var actual, expected any
	if err := json.Unmarshal([]byte(out), &actual); err != nil {
		t.Fatal(err)
	}
	fixtureData, err := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "reference-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("CLI build opencode-go playwright differs from reference fixture")
	}

	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	if code, _, _ := runCLI(t, []string{"build", "blood", "--out", outDir}, env, assets); code != 0 {
		t.Fatalf("build --out failed")
	}
	if _, err := os.Stat(filepath.Join(outDir, "skills", "blood", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "commands", "blood.md")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(t, []string{"build", "starter", "--out", outDir}, env, assets); code == 0 {
		t.Fatal("build into non-empty directory should fail")
	}
}

func TestInstallLifecycle(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	code, out, stderr := runCLI(t, []string{"install", "starter"}, env, assets)
	if code != 0 {
		t.Fatalf("install failed: %s %s", out, stderr)
	}
	if !strings.Contains(out, "Installed modules: safety, agents, skill-overrides.") {
		t.Fatalf("missing install message: %s", out)
	}
	code, statusOut, _ := runCLI(t, []string{"status", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("status failed: %s", statusOut)
	}
	var status struct {
		Installed bool     `json:"installed"`
		Modules   []string `json:"modules"`
	}
	if err := json.Unmarshal([]byte(statusOut), &status); err != nil || !status.Installed || !reflect.DeepEqual(status.Modules, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("unexpected status: %s %v", statusOut, err)
	}
	code, doctorOut, _ := runCLI(t, []string{"doctor", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("doctor failed: %s", doctorOut)
	}
	var doctor map[string]any
	if err := json.Unmarshal([]byte(doctorOut), &doctor); err != nil || doctor["ok"] != true {
		t.Fatalf("unexpected doctor: %s %v", doctorOut, err)
	}

	schemaDir := t.TempDir()
	schemaFile := filepath.Join(schemaDir, "schema.json")
	if err := os.WriteFile(schemaFile, []byte(`{"type":"object","required":["$schema"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runCLI(t, []string{"doctor", "--schema-file", schemaFile}, env, assets); code != 0 {
		t.Fatalf("schema doctor failed: %s", out)
	}

	code, out, _ = runCLI(t, []string{"uninstall", "--dry-run"}, env, assets)
	if code != 0 || !strings.Contains(out, "Would remove") {
		t.Fatalf("unexpected uninstall dry: %d %s", code, out)
	}
	if code, _, _ := runCLI(t, []string{"status"}, env, assets); code != 0 {
		t.Fatal("dry-run uninstall changed installation")
	}
	code, out, _ = runCLI(t, []string{"uninstall"}, env, assets)
	if code != 0 || !strings.Contains(out, "Removed") {
		t.Fatalf("uninstall failed: %d %s", code, out)
	}
	if code, _, _ := runCLI(t, []string{"status"}, env, assets); code != 1 {
		t.Fatal("status should fail after uninstall")
	}
}

func TestInteractiveInstall(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	code, out, stderr := runCLIWithInput(t, []string{"install"}, env, assets, "blood,opencode-go\nplaywright-mcp\n")
	if code != 0 {
		t.Fatalf("interactive install failed: %d %s %s", code, out, stderr)
	}
	if !strings.Contains(out, "Select presets") || !strings.Contains(out, "Extra modules") {
		t.Fatalf("missing prompts: %s", out)
	}
	code, statusOut, _ := runCLI(t, []string{"status", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("status failed: %s", statusOut)
	}
	var status struct {
		Modules []string `json:"modules"`
	}
	if err := json.Unmarshal([]byte(statusOut), &status); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"safety", "agents", "skill-overrides", "security-commands", "workflow-commands",
		"formatters", "blood-skill", "opencode-go-models", "playwright-mcp",
	}
	if !reflect.DeepEqual(status.Modules, want) {
		t.Fatalf("modules = %v, want %v", status.Modules, want)
	}

	_, defaultEnv := tempEnv(t)
	code, out, stderr = runCLIWithInput(t, []string{"install"}, defaultEnv, assets, "\n\n")
	if code != 0 || !strings.Contains(out, "Installed modules: safety, agents, skill-overrides.") {
		t.Fatalf("default interactive failed: %d %s %s", code, out, stderr)
	}
	code, statusOut, _ = runCLI(t, []string{"status", "--json"}, defaultEnv, assets)
	if code != 0 {
		t.Fatalf("status failed: %s", statusOut)
	}
	if err := json.Unmarshal([]byte(statusOut), &status); err != nil || !reflect.DeepEqual(status.Modules, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("unexpected default module list: %s", statusOut)
	}

	_, customEnv := tempEnv(t)
	code, _, stderr = runCLIWithInput(t, []string{"install"}, customEnv, assets, "0\nplaywright-mcp\n")
	if code != 0 {
		t.Fatalf("custom module selection failed: %d %s", code, stderr)
	}
	code, statusOut, _ = runCLI(t, []string{"status", "--json"}, customEnv, assets)
	if code != 0 || !strings.Contains(statusOut, `"playwright-mcp"`) {
		t.Fatalf("unexpected custom selection: %s", statusOut)
	}

	_, eofEnv := tempEnv(t)
	code, _, stderr = runCLIWithInput(t, []string{"install"}, eofEnv, assets, "")
	if code == 0 || !strings.Contains(stderr, "no selection provided") {
		t.Fatalf("EOF should fail with help: %d %q", code, stderr)
	}
	_, badEnv := tempEnv(t)
	code, _, stderr = runCLIWithInput(t, []string{"install"}, badEnv, assets, "99\n")
	if code == 0 || !strings.Contains(stderr, "invalid preset selection") {
		t.Fatalf("invalid preset should fail: %d %q", code, stderr)
	}
}

func TestCLIErrors(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	if code, _, stderr := runCLI(t, []string{"install", "does-not-exist"}, env, assets); code == 0 || !strings.Contains(stderr, "ERROR:") {
		t.Fatalf("expected error: code=%d stderr=%q", code, stderr)
	}
	if code, _, _ := runCLI(t, []string{"install", "--bogus"}, env, assets); code == 0 {
		t.Fatal("unknown option should fail")
	}
	if code, _, _ := runCLI(t, []string{"unknown-command"}, env, assets); code == 0 {
		t.Fatal("unknown command should fail")
	}
}

func TestDriftCLI(t *testing.T) {
	root := t.TempDir()
	modulesDir := filepath.Join(root, "repo")
	upstreamDir := filepath.Join(root, "upstream")
	overrideDir := filepath.Join(modulesDir, "modules", "skill-overrides", "files", "skills", "demo")
	upstreamDemo := filepath.Join(upstreamDir, "demo")
	for _, dir := range []string{overrideDir, upstreamDemo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "SKILL.md"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(upstreamDemo, "SKILL.md"), []byte("upstream"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("upstream"))
	manifest := map[string]any{
		"version": 1,
		"skills": map[string]any{
			"demo": map[string]any{
				"source":        "example/demo",
				"upstreamPath":  "skills/demo",
				"localChanges":  "test",
				"snapshotFiles": map[string]string{"SKILL.md": hex.EncodeToString(sum[:])},
			},
		},
	}
	manifestData, _ := json.Marshal(manifest)
	manifestPath := filepath.Join(modulesDir, "modules", "skill-overrides", "manifest.json")
	if err := os.WriteFile(manifestPath, manifestData, 0o644); err != nil {
		t.Fatal(err)
	}
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	args := []string{"drift", "--modules-dir", modulesDir, "--upstream-dir", upstreamDir}
	if code, out, stderr := runCLI(t, args, env, assets); code != 0 || !strings.Contains(out, "No skill drift") {
		t.Fatalf("clean drift failed: %d %s %s", code, out, stderr)
	}
	if err := os.WriteFile(filepath.Join(upstreamDemo, "SKILL.md"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := runCLI(t, args, env, assets); code == 0 || !strings.Contains(out, "DRIFT: demo") {
		t.Fatalf("expected drift: %d %s", code, out)
	}
	if code, out, _ := runCLI(t, append(args, "--record"), env, assets); code != 0 || !strings.Contains(out, "Recorded demo") {
		t.Fatalf("record failed: %d %s", code, out)
	}
	if code, out, _ := runCLI(t, args, env, assets); code != 0 {
		t.Fatalf("drift after record failed: %d %s", code, out)
	}
}

func TestCommandHelpAndArgumentValidation(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	helpCases := map[string]string{
		"install":    "--force",
		"init":       "--modules",
		"modules":    "--json",
		"presets":    "--json",
		"build":      "--out",
		"status":     "--config-dir",
		"refresh":    "--restart-service",
		"doctor":     "--schema-file",
		"diff":       "--exit-code",
		"validate":   "--schema-file",
		"uninstall":  "--purge",
		"drift":      "--upstream-dir",
		"completion": "powershell",
		"update":     "--check",
	}
	for command, expectedFlag := range helpCases {
		code, out, stderr := runCLI(t, []string{command, "--help"}, env, assets)
		if code != 0 {
			t.Fatalf("%s --help exit = %d: %s", command, code, stderr)
		}
		if !strings.Contains(out, "Usage:") || !strings.Contains(out, expectedFlag) {
			t.Fatalf("%s --help missing usage or %s:\n%s", command, expectedFlag, out)
		}
	}

	for _, command := range []string{"modules", "presets", "status", "refresh", "doctor", "uninstall", "drift", "update"} {
		code, _, stderr := runCLI(t, []string{command, "unexpected-argument"}, env, assets)
		if code == 0 || !strings.Contains(stderr, "does not accept positional arguments") {
			t.Fatalf("%s accepted unexpected positional argument: code=%d stderr=%q", command, code, stderr)
		}
	}
	if code, _, stderr := runCLI(t, []string{"install", "--config-dir"}, env, assets); code == 0 || !strings.Contains(stderr, "requires a value") {
		t.Fatalf("missing option value was not rejected: code=%d stderr=%q", code, stderr)
	}
	if code, _, stderr := runCLI(t, []string{"doctor", "--schema", "--schema-file", "schema.json"}, env, assets); code == 0 || !strings.Contains(stderr, "use either") {
		t.Fatalf("conflicting doctor schema flags were not rejected: code=%d stderr=%q", code, stderr)
	}
	if code, _, _ := runCLI(t, []string{"build"}, env, assets); code == 0 {
		t.Fatal("build without modules/presets should fail")
	}
	if code, _, stderr := runCLI(t, []string{"install", "starter", "--restart-service", "--no-restart-service"}, env, assets); code == 0 || !strings.Contains(stderr, "not both") {
		t.Fatalf("conflicting restart flags were not rejected: %d %q", code, stderr)
	}
	if code, _, _ := runCLI(t, []string{"diff", "missing"}, env, assets); code == 0 {
		t.Fatal("diff with unknown name should fail")
	}
}

func TestCustomModulesPresetsDiffValidateCLI(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	writeCLIFile(t, root, "config/opencode-kit/modules/extra/module.json", `{"name":"extra","description":"extra"}`)
	writeCLIFile(t, root, "config/opencode-kit/modules/extra/config.json", `{"extra":true}`)
	writeCLIFile(t, root, "config/opencode-kit/presets/custom.json", `{"name":"custom","modules":["extra"]}`)

	code, out, stderr := runCLI(t, []string{"modules", "--json"}, env, assets)
	if code != 0 || !strings.Contains(out, `"extra"`) {
		t.Fatalf("modules failed: %s %s", out, stderr)
	}
	code, out, stderr = runCLI(t, []string{"presets", "--json"}, env, assets)
	if code != 0 || !strings.Contains(out, `"custom"`) {
		t.Fatalf("presets failed: %s %s", out, stderr)
	}
	code, out, stderr = runCLI(t, []string{"build", "custom"}, env, assets)
	if code != 0 || !strings.Contains(out, `"extra": true`) {
		t.Fatalf("build custom failed: %s %s", out, stderr)
	}
	code, out, stderr = runCLI(t, []string{"install", "custom"}, env, assets)
	if code != 0 {
		t.Fatalf("install custom failed: %s %s", out, stderr)
	}
	if code, out, stderr := runCLI(t, []string{"doctor"}, env, assets); code != 0 {
		t.Fatalf("doctor failed: %s %s", out, stderr)
	}
	code, out, _ = runCLI(t, []string{"diff"}, env, assets)
	if code != 0 || !strings.Contains(out, "No differences.") {
		t.Fatalf("unexpected same diff: %d %s", code, out)
	}
	code, out, _ = runCLI(t, []string{"diff", "starter", "--exit-code"}, env, assets)
	if code != 1 || !strings.Contains(out, "Diff: current extra -> target safety, agents, skill-overrides") {
		t.Fatalf("unexpected exit-code diff: %d %s", code, out)
	}
	code, out, _ = runCLI(t, []string{"diff", "starter", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("json diff failed: %d %s", code, out)
	}
	var diffResult map[string]any
	if err := json.Unmarshal([]byte(out), &diffResult); err != nil || diffResult["hasDifferences"] != true {
		t.Fatalf("unexpected json diff: %s %v", out, err)
	}
	if _, ok := diffResult["currentModules"]; !ok {
		t.Fatalf("missing currentModules in json diff: %s", out)
	}

	configPath := writeCLIFile(t, root, "standalone.jsonc", `{"model":"x"}`)
	code, out, _ = runCLI(t, []string{"validate", configPath}, env, assets)
	if code != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("validate file failed: %d %s", code, out)
	}
	badPath := writeCLIFile(t, root, "bad.json", `{invalid`)
	code, out, _ = runCLI(t, []string{"validate", badPath, "--json"}, env, assets)
	if code != 1 {
		t.Fatalf("validate invalid exit = %d: %s", code, out)
	}
	var validationResult map[string]any
	if err := json.Unmarshal([]byte(out), &validationResult); err != nil || validationResult["ok"] != false {
		t.Fatalf("unexpected validation json: %s %v", out, err)
	}
	if code, _, _ := runCLI(t, []string{"validate"}, env, assets); code == 0 {
		t.Fatal("validate without path should fail")
	}
}

func TestDoctorFixAndUninstallPurgeCLI(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	if code, out, stderr := runCLI(t, []string{"install", "starter"}, env, assets); code != 0 {
		t.Fatalf("install failed: %d %s %s", code, out, stderr)
	}
	agentsLink := filepath.Join(root, "config", "opencode", "AGENTS.md")
	if err := os.Remove(agentsLink); err != nil {
		t.Fatal(err)
	}

	code, out, stderr := runCLI(t, []string{"doctor", "--fix", "--dry-run"}, env, assets)
	if code != 0 || !strings.Contains(out, "Would link") {
		t.Fatalf("unexpected fix dry-run: %d %s %s", code, out, stderr)
	}
	if _, err := os.Lstat(agentsLink); !os.IsNotExist(err) {
		t.Fatal("fix dry-run changed filesystem")
	}
	if code, _, stderr := runCLI(t, []string{"doctor", "--dry-run"}, env, assets); code == 0 || !strings.Contains(stderr, "requires --fix") {
		t.Fatalf("doctor dry-run without fix should fail: %d %q", code, stderr)
	}

	code, out, stderr = runCLI(t, []string{"doctor", "--fix", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("doctor fix failed: %d %s %s", code, out, stderr)
	}
	var repairResult struct {
		Repaired bool `json:"repaired"`
		DryRun   bool `json:"dryRun"`
		Doctor   struct {
			OK bool `json:"ok"`
		} `json:"doctor"`
	}
	if err := json.Unmarshal([]byte(out), &repairResult); err != nil {
		t.Fatal(err)
	}
	if !repairResult.Repaired || repairResult.DryRun || !repairResult.Doctor.OK {
		t.Fatalf("unexpected repair result: %s", out)
	}
	if _, err := os.Lstat(agentsLink); err != nil {
		t.Fatalf("fix did not restore link: %v", err)
	}

	dataDir := filepath.Join(root, "data", "opencode-kit")
	code, out, stderr = runCLI(t, []string{"uninstall", "--purge", "--dry-run"}, env, assets)
	if code != 0 || !strings.Contains(out, "Would remove managed module data") {
		t.Fatalf("unexpected purge dry-run: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(dataDir); err != nil {
		t.Fatal("purge dry-run removed managed data")
	}
	code, out, stderr = runCLI(t, []string{"uninstall", "--purge"}, env, assets)
	if code != 0 || !strings.Contains(out, "Removed managed module data") {
		t.Fatalf("unexpected purge: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("managed data still exists: %v", err)
	}
}

func TestCompletionCLI(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	cases := map[string][]string{
		"bash":       {"complete -F _opencode_kit opencode-kit", "init", "modules", "presets", "--fix", "--purge", "completion"},
		"zsh":        {"#compdef opencode-kit", "_opencode_kit", "modules", "presets", "--fix", "completion"},
		"fish":       {"complete -c opencode-kit", "modules", "presets", "-l fix", "-l purge", "completion"},
		"powershell": {"Register-ArgumentCompleter", "'modules'", "'presets'", "'doctor'", "'--fix'", "'--purge'", "'completion'"},
	}
	for shell, expected := range cases {
		code, out, stderr := runCLI(t, []string{"completion", shell}, env, assets)
		if code != 0 {
			t.Fatalf("completion %s failed: %d %s", shell, code, stderr)
		}
		for _, fragment := range expected {
			if !strings.Contains(out, fragment) {
				t.Fatalf("completion %s missing %q:\n%s", shell, fragment, out)
			}
		}
	}
	if code, _, stderr := runCLI(t, []string{"completion", "tcsh"}, env, assets); code == 0 || !strings.Contains(stderr, "unsupported shell") {
		t.Fatalf("unsupported shell was not rejected: %d %q", code, stderr)
	}
	if code, _, _ := runCLI(t, []string{"completion"}, env, assets); code == 0 {
		t.Fatal("completion without shell should fail")
	}
	if code, _, _ := runCLI(t, []string{"completion", "bash", "zsh"}, env, assets); code == 0 {
		t.Fatal("completion with extra args should fail")
	}
}

func TestUpdateCLI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/releases/tag/v0.3.0", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("release"))
	}))
	defer server.Close()
	_, env := tempEnv(t)
	env["OPENCODE_KIT_RELEASE_BASE_URL"] = server.URL
	assets := os.DirFS(repoRoot(t))

	code, out, stderr := runCLI(t, []string{"update", "--check"}, env, assets)
	if code != 0 || !strings.Contains(out, "Update available: 0.1.0 -> 0.3.0") {
		t.Fatalf("unexpected update check: %d %s %s", code, out, stderr)
	}
	code, out, stderr = runCLI(t, []string{"update", "--check", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("update check json failed: %d %s", code, stderr)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(out), &result); err != nil || result["updateAvailable"] != true || result["updated"] != false || result["targetVersion"] != "0.3.0" {
		t.Fatalf("unexpected update json: %s %v", out, err)
	}
	code, out, stderr = runCLI(t, []string{"update", "--version", "0.1.0"}, env, assets)
	if code != 0 || !strings.Contains(out, "already installed") {
		t.Fatalf("unexpected same-version update: %d %s %s", code, out, stderr)
	}
	if code, _, stderr := runCLI(t, []string{"update", "extra"}, env, assets); code == 0 || !strings.Contains(stderr, "does not accept positional arguments") {
		t.Fatalf("update accepted positional argument: %d %q", code, stderr)
	}
}

func TestInitCommand(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	code, out, stderr := runCLI(t, []string{"init", "module", "my-module", "--description", "My module"}, env, assets)
	if code != 0 || !strings.Contains(out, "Created module") {
		t.Fatalf("init module failed: %d %s %s", code, out, stderr)
	}
	moduleFile := filepath.Join(root, "config", "opencode-kit", "modules", "my-module", "module.json")
	data, err := os.ReadFile(moduleFile)
	if err != nil {
		t.Fatal(err)
	}
	var moduleManifest map[string]any
	if err := json.Unmarshal(data, &moduleManifest); err != nil {
		t.Fatal(err)
	}
	if moduleManifest["name"] != "my-module" || moduleManifest["description"] != "My module" {
		t.Fatalf("unexpected module manifest: %#v", moduleManifest)
	}
	if code, _, _ := runCLI(t, []string{"init", "module", "my-module"}, env, assets); code == 0 {
		t.Fatal("init module should refuse to overwrite existing module")
	}
	if code, _, _ := runCLI(t, []string{"init", "module", "Bad_ID"}, env, assets); code == 0 {
		t.Fatal("init module should reject invalid id")
	}

	code, out, stderr = runCLI(t, []string{"init", "preset", "my-preset", "--modules", "safety,my-module", "--description", "My preset"}, env, assets)
	if code != 0 || !strings.Contains(out, "Created preset") {
		t.Fatalf("init preset failed: %d %s %s", code, out, stderr)
	}
	presetFile := filepath.Join(root, "config", "opencode-kit", "presets", "my-preset.json")
	data, err = os.ReadFile(presetFile)
	if err != nil {
		t.Fatal(err)
	}
	var presetManifest struct {
		Name    string   `json:"name"`
		Modules []string `json:"modules"`
	}
	if err := json.Unmarshal(data, &presetManifest); err != nil {
		t.Fatal(err)
	}
	if presetManifest.Name != "my-preset" || !reflect.DeepEqual(presetManifest.Modules, []string{"safety", "my-module"}) {
		t.Fatalf("unexpected preset manifest: %s", data)
	}
	code, out, stderr = runCLI(t, []string{"build", "my-preset"}, env, assets)
	var builtConfig map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &builtConfig) != nil || builtConfig["$schema"] == nil {
		t.Fatalf("scaffolded preset did not build: %d %s %s", code, out, stderr)
	}
	if code, _, _ := runCLI(t, []string{"init", "preset", "bad-preset", "--modules", "does-not-exist"}, env, assets); code == 0 {
		t.Fatal("init preset should reject unknown module")
	}
	if code, _, _ := runCLI(t, []string{"init", "preset", "missing-modules"}, env, assets); code == 0 {
		t.Fatal("init preset without --modules should fail")
	}

	explicitDir := filepath.Join(root, "custom-root")
	code, out, stderr = runCLI(t, []string{"init", "module", "custom-module", "--user-dir", explicitDir}, env, assets)
	if code != 0 || !strings.Contains(out, "Created module") {
		t.Fatalf("init module with user-dir failed: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(filepath.Join(explicitDir, "modules", "custom-module", "module.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCompletionInstallCLI(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	bashPath := filepath.Join(root, "data", "bash-completion", "completions", "opencode-kit")

	code, out, stderr := runCLI(t, []string{"completion", "--install", "--shell", "bash", "--dry-run"}, env, assets)
	if code != 0 || !strings.Contains(out, "Would install bash completion") || !strings.Contains(out, bashPath) {
		t.Fatalf("unexpected bash dry-run: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(bashPath); !os.IsNotExist(err) {
		t.Fatal("completion dry-run wrote file")
	}
	code, out, stderr = runCLI(t, []string{"completion", "--install", "--shell", "bash"}, env, assets)
	if code != 0 || !strings.Contains(out, "Installed bash completion") {
		t.Fatalf("bash install failed: %d %s %s", code, out, stderr)
	}
	data, err := os.ReadFile(bashPath)
	if err != nil || !strings.Contains(string(data), "complete -F _opencode_kit opencode-kit") {
		t.Fatalf("unexpected bash completion file: %q %v", data, err)
	}
	code, out, _ = runCLI(t, []string{"completion", "--install", "--shell", "bash"}, env, assets)
	if code != 0 || !strings.Contains(out, "already up to date") {
		t.Fatalf("expected up-to-date message: %d %s", code, out)
	}

	env["SHELL"] = "/usr/bin/fish"
	code, out, stderr = runCLI(t, []string{"completion", "--install"}, env, assets)
	fishPath := filepath.Join(root, "config", "fish", "completions", "opencode-kit.fish")
	if code != 0 || !strings.Contains(out, fishPath) {
		t.Fatalf("fish install failed: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(fishPath); err != nil {
		t.Fatal(err)
	}

	code, out, stderr = runCLI(t, []string{"completion", "zsh", "--install"}, env, assets)
	zshPath := filepath.Join(root, "home", ".zsh", "completions", "_opencode-kit")
	if code != 0 || !strings.Contains(out, zshPath) || !strings.Contains(out, "fpath=") {
		t.Fatalf("zsh install failed: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(zshPath); err != nil {
		t.Fatal(err)
	}

	code, out, stderr = runCLI(t, []string{"completion", "--install", "--shell", "powershell"}, env, assets)
	psPath := filepath.Join(root, "data", "opencode-kit", "completions", "opencode-kit.ps1")
	if code != 0 || !strings.Contains(out, psPath) || !strings.Contains(out, "$PROFILE") {
		t.Fatalf("powershell install failed: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(psPath); err != nil {
		t.Fatal(err)
	}

	delete(env, "SHELL")
	if code, _, stderr := runCLI(t, []string{"completion", "--install"}, env, assets); code == 0 || !strings.Contains(stderr, "could not detect shell") {
		t.Fatalf("missing SHELL was not rejected: %d %q", code, stderr)
	}
}

func TestStatusDetailsAndShortCLI(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	if code, out, stderr := runCLI(t, []string{"install", "starter"}, env, assets); code != 0 {
		t.Fatalf("install failed: %s %s", out, stderr)
	}
	code, out, _ := runCLI(t, []string{"status"}, env, assets)
	if code != 0 || !strings.Contains(out, "Matching presets: starter") {
		t.Fatalf("unexpected status output: %d %s", code, out)
	}
	code, out, _ = runCLI(t, []string{"status", "--short"}, env, assets)
	if code != 0 || strings.TrimSpace(out) != "installed: safety, agents, skill-overrides" {
		t.Fatalf("unexpected short status: %d %q", code, out)
	}
	code, out, _ = runCLI(t, []string{"status", "--json"}, env, assets)
	var status struct {
		Presets   []string `json:"presets"`
		Overrides []string `json:"overrides"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &status) != nil || !reflect.DeepEqual(status.Presets, []string{"starter"}) {
		t.Fatalf("unexpected json status: %s", out)
	}
	if code, out, _ := runCLI(t, []string{"uninstall"}, env, assets); code != 0 {
		t.Fatalf("uninstall failed: %s", out)
	}
	code, out, _ = runCLI(t, []string{"status", "--short"}, env, assets)
	if code != 1 || strings.TrimSpace(out) != "not installed" {
		t.Fatalf("unexpected short uninstalled status: %d %q", code, out)
	}
}

func TestCommandJSONTopLevelKeys(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	if code, out, stderr := runCLI(t, []string{"install", "starter"}, env, assets); code != 0 {
		t.Fatalf("install failed: %s %s", out, stderr)
	}
	configPath := writeCLIFile(t, root, "config.json", `{"model":"x"}`)
	checks := []struct {
		args []string
		keys []string
	}{
		{[]string{"modules", "--json"}, []string{"name"}},
		{[]string{"presets", "--json"}, []string{"name", "modules"}},
		{[]string{"status", "--json"}, []string{"installed", "entries", "issues"}},
		{[]string{"doctor", "--json"}, []string{"ok", "checks"}},
		{[]string{"diff", "starter", "--json"}, []string{"modules", "hasDifferences", "configChanged", "files"}},
		{[]string{"validate", configPath, "--json"}, []string{"path", "kind", "ok"}},
	}
	for _, check := range checks {
		code, out, stderr := runCLI(t, check.args, env, assets)
		if code != 0 {
			t.Fatalf("%v failed: %s %s", check.args, out, stderr)
		}
		var payload any
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("%v invalid JSON: %v", check.args, err)
		}
		objects := []map[string]any{}
		switch typed := payload.(type) {
		case map[string]any:
			objects = append(objects, typed)
		case []any:
			if len(typed) == 0 {
				t.Fatalf("%v returned empty JSON array", check.args)
			}
			for _, item := range typed {
				object, ok := item.(map[string]any)
				if !ok {
					t.Fatalf("%v array item is not an object: %#v", check.args, item)
				}
				objects = append(objects, object)
			}
		default:
			t.Fatalf("%v unexpected JSON type %T", check.args, payload)
		}
		for _, key := range check.keys {
			if _, ok := objects[0][key]; !ok {
				t.Fatalf("%v JSON missing %q: %s", check.args, key, out)
			}
		}
	}
}
