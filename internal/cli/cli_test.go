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
	if err := os.MkdirAll(env["HOME"], 0o755); err != nil {
		t.Fatal(err)
	}
	return root, env
}

func runCLI(t *testing.T, args []string, env install.Env, assets fs.FS) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, Options{
		Assets:  assets,
		Version: "0.1.0",
		Env:     env,
		Stdout:  &stdout,
		Stderr:  &stderr,
	})
	return code, stdout.String(), stderr.String()
}

func TestHelpVersionProfilesAndBuild(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	if code, _, _ := runCLI(t, []string{"--help"}, env, assets); code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	if code, out, _ := runCLI(t, []string{"--version"}, env, assets); code != 0 || strings.TrimSpace(out) != "0.1.0" {
		t.Fatalf("version output = %q", out)
	}
	code, out, _ := runCLI(t, []string{"profiles", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("profiles exit = %d", code)
	}
	var profiles []map[string]any
	if err := json.Unmarshal([]byte(out), &profiles); err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 2 || profiles[0]["name"] != "default" || profiles[1]["name"] != "maintainer" {
		t.Fatalf("unexpected profiles: %#v", profiles)
	}

	code, out, _ = runCLI(t, []string{"build", "maintainer"}, env, assets)
	if code != 0 {
		t.Fatalf("build maintainer exit = %d", code)
	}
	var actual, expected any
	if err := json.Unmarshal([]byte(out), &actual); err != nil {
		t.Fatal(err)
	}
	fixtureData, err := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "maintainer-config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("CLI build maintainer differs from reference fixture")
	}

	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	code, _, _ = runCLI(t, []string{"build", "default", "--out", outDir}, env, assets)
	if code != 0 {
		t.Fatalf("build --out failed")
	}
	if _, err := os.Stat(filepath.Join(outDir, "skills", "brainstorming", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(t, []string{"build", "default", "--out", outDir}, env, assets); code == 0 {
		t.Fatal("build into non-empty directory should fail")
	}
}

func TestInstallLifecycle(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))

	code, out, stderr := runCLI(t, []string{"install", "default"}, env, assets)
	if code != 0 {
		t.Fatalf("install failed: %s %s %s", out, stderr, "")
	}
	if !strings.Contains(out, `Installed profile "default"`) {
		t.Fatalf("missing install message: %s", out)
	}
	code, statusOut, _ := runCLI(t, []string{"status", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("status failed: %s", statusOut)
	}
	var status map[string]any
	if err := json.Unmarshal([]byte(statusOut), &status); err != nil || status["profile"] != "default" {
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

func TestCLIErrors(t *testing.T) {
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	code, _, stderr := runCLI(t, []string{"install", "does-not-exist"}, env, assets)
	if code == 0 || !strings.Contains(stderr, "ERROR:") {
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
	assetsDir := filepath.Join(root, "assets")
	upstreamDir := filepath.Join(root, "upstream")
	overrideDir := filepath.Join(assetsDir, "components", "skills-overrides", "files", "skills", "demo")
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
	manifestPath := filepath.Join(assetsDir, "components", "skills-overrides", "manifest.json")
	if err := os.WriteFile(manifestPath, manifestData, 0o644); err != nil {
		t.Fatal(err)
	}
	_, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	args := []string{"drift", "--assets-dir", assetsDir, "--upstream-dir", upstreamDir}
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
		"profiles":   "--json",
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

	for _, command := range []string{"profiles", "status", "refresh", "doctor", "uninstall", "drift"} {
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
		t.Fatal("build without a profile should fail")
	}
}

func TestCustomAssetsOverlayDiffValidateCLI(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	writeFile := func(relative, content string) string {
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
	writeFile("config/opencode-kit/components/extra/component.json", `{"name":"extra","description":"extra"}`)
	writeFile("config/opencode-kit/components/extra/config.json", `{"extra":true}`)
	writeFile("config/opencode-kit/profiles/custom/profile.json", `{"name":"custom","components":["extra"]}`)
	overlay := writeFile("overlay.jsonc", `{"model":"cli-overlay-model"}`)

	code, out, stderr := runCLI(t, []string{"profiles", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("profiles failed: %s %s", out, stderr)
	}
	if !strings.Contains(out, `"custom"`) {
		t.Fatalf("custom profile missing from profiles output: %s", out)
	}

	code, out, stderr = runCLI(t, []string{"build", "custom", "--overlay", overlay}, env, assets)
	if code != 0 {
		t.Fatalf("build custom failed: %s %s", out, stderr)
	}
	var built map[string]any
	if err := json.Unmarshal([]byte(out), &built); err != nil {
		t.Fatal(err)
	}
	if built["model"] != "cli-overlay-model" {
		t.Fatalf("overlay not applied: %#v", built)
	}

	code, out, stderr = runCLI(t, []string{"install", "custom", "--overlay", overlay}, env, assets)
	if code != 0 {
		t.Fatalf("install custom failed: %s %s", out, stderr)
	}
	code, out, stderr = runCLI(t, []string{"doctor"}, env, assets)
	if code != 0 {
		t.Fatalf("doctor failed: %s %s", out, stderr)
	}

	code, out, _ = runCLI(t, []string{"diff"}, env, assets)
	if code != 0 || !strings.Contains(out, "No differences.") {
		t.Fatalf("unexpected same diff: %d %s", code, out)
	}
	code, out, _ = runCLI(t, []string{"diff", "default", "--exit-code"}, env, assets)
	if code != 1 || !strings.Contains(out, "Diff: current custom -> target default") {
		t.Fatalf("unexpected exit-code diff: %d %s", code, out)
	}
	code, out, _ = runCLI(t, []string{"diff", "default", "--json"}, env, assets)
	if code != 0 {
		t.Fatalf("json diff failed: %d %s", code, out)
	}
	var diffResult map[string]any
	if err := json.Unmarshal([]byte(out), &diffResult); err != nil || diffResult["hasDifferences"] != true {
		t.Fatalf("unexpected json diff: %s %v", out, err)
	}

	configPath := writeFile("standalone.jsonc", `{"model":"x"}`)
	code, out, _ = runCLI(t, []string{"validate", configPath}, env, assets)
	if code != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("validate file failed: %d %s", code, out)
	}
	badPath := writeFile("bad.json", `{invalid`)
	code, out, _ = runCLI(t, []string{"validate", badPath, "--json"}, env, assets)
	if code != 1 {
		t.Fatalf("validate invalid exit = %d: %s", code, out)
	}
	var validationResult map[string]any
	if err := json.Unmarshal([]byte(out), &validationResult); err != nil || validationResult["ok"] != false {
		t.Fatalf("unexpected validation json: %s %v", out, err)
	}
	if code, _, _ := runCLI(t, []string{"diff", "one", "two"}, env, assets); code == 0 {
		t.Fatal("diff with two profiles should fail")
	}
	if code, _, _ := runCLI(t, []string{"validate"}, env, assets); code == 0 {
		t.Fatal("validate without path should fail")
	}
}

func TestDoctorFixAndUninstallPurgeCLI(t *testing.T) {
	root, env := tempEnv(t)
	assets := os.DirFS(repoRoot(t))
	if code, out, stderr := runCLI(t, []string{"install", "default"}, env, assets); code != 0 {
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
	if code != 0 || !strings.Contains(out, "Would remove managed profile data") {
		t.Fatalf("unexpected purge dry-run: %d %s %s", code, out, stderr)
	}
	if _, err := os.Stat(dataDir); err != nil {
		t.Fatal("purge dry-run removed managed data")
	}
	code, out, stderr = runCLI(t, []string{"uninstall", "--purge"}, env, assets)
	if code != 0 || !strings.Contains(out, "Removed managed profile data") {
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
		"bash":       {"complete -F _opencode_kit opencode-kit", "--fix", "--purge", "completion"},
		"zsh":        {"#compdef opencode-kit", "_opencode_kit", "--fix", "completion"},
		"fish":       {"complete -c opencode-kit", "-l fix", "-l purge", "completion"},
		"powershell": {"Register-ArgumentCompleter", "'doctor'", "'--fix'", "'--purge'", "'completion'"},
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
