package install

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/cggherasim/opencode-kit/internal/schema"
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

func copyEnv() Env {
	env := Env{}
	for key, value := range EnvFromOS() {
		env[key] = value
	}
	return env
}

func setup(t *testing.T) (string, Env, Paths) {
	t.Helper()
	root := t.TempDir()
	env := copyEnv()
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
	paths, err := ResolvePaths(env, "")
	if err != nil {
		t.Fatal(err)
	}
	return root, env, paths
}

func skipPOSIXShellTest(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("test uses a POSIX shell script as a fake opencode binary")
	}
}

func optionsFor(t *testing.T, env Env, names ...string) InstallOptions {
	t.Helper()
	return InstallOptions{Names: names, Assets: os.DirFS(repoRoot(t)), Env: env, Version: "0.4.0"}
}

func loadedSchemaForTest(doc any) *schema.LoadedSchema {
	return &schema.LoadedSchema{URL: "https://opencode-kit.invalid/schema.json", Doc: doc, Externals: map[string]any{}}
}

func fakeOpencode(t *testing.T, root string, env Env, exitCode int) (Env, string) {
	t.Helper()
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "opencode.log")
	script := filepath.Join(bin, "opencode")
	content := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$FAKE_OPENCODE_LOG\"\nexit " + string(rune('0'+exitCode)) + "\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeEnv := copyEnv()
	for key, value := range env {
		fakeEnv[key] = value
	}
	fakeEnv["PATH"] = bin + string(os.PathListSeparator) + env["PATH"]
	fakeEnv["FAKE_OPENCODE_LOG"] = logPath
	return fakeEnv, logPath
}

func writeInstallTestFile(t *testing.T, root, relative, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readStateForTest(t *testing.T, paths Paths) State {
	t.Helper()
	data, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestFreshInstallAndDoctor(t *testing.T) {
	_, env, paths := setup(t)
	result, err := Install(optionsFor(t, env, "starter"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) == 0 {
		t.Fatal("expected install messages")
	}
	for _, entry := range []string{"opencode.json", "AGENTS.md", "agents", "skills"} {
		target := filepath.Join(paths.ConfigDir, entry)
		info, err := os.Lstat(target)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s is not a symlink", target)
		}
		link, _ := os.Readlink(target)
		if link != filepath.Join(paths.ManagedDir, entry) {
			t.Fatalf("%s -> %s", target, link)
		}
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "commands")); !os.IsNotExist(err) {
		t.Fatal("starter should not link commands")
	}
	state := readStateForTest(t, paths)
	if state.Version != 2 || !reflect.DeepEqual(state.Modules, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("unexpected state: %#v", state)
	}

	status, err := Status(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed || !reflect.DeepEqual(status.Modules, state.Modules) || len(status.Issues) != 0 {
		t.Fatalf("unexpected status: %#v", status)
	}
	for _, entry := range status.Entries {
		if entry.Status != "ok" {
			t.Fatalf("entry not ok: %#v", entry)
		}
	}
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed: %#v %v", doctor.Checks, err)
	}
}

func TestReinstallAndModuleSwitching(t *testing.T) {
	_, env, paths := setup(t)
	options := optionsFor(t, env, "starter")
	if _, err := Install(options); err != nil {
		t.Fatal(err)
	}
	first := readStateForTest(t, paths)
	rerun, err := Install(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(rerun.Messages, "\n"), "already installed and up to date") {
		t.Fatalf("expected idempotent message: %v", rerun.Messages)
	}
	second := readStateForTest(t, paths)
	if second.InstalledAt != first.InstalledAt {
		t.Fatal("installedAt should be preserved")
	}

	if _, err := Install(optionsFor(t, env, "opencode-go", "playwright")); err != nil {
		t.Fatal(err)
	}
	configData, err := os.ReadFile(filepath.Join(paths.ConfigDir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	var actual, expected any
	if err := json.Unmarshal(configData, &actual); err != nil {
		t.Fatal(err)
	}
	fixtureData, _ := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "reference-config.json"))
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("opencode-go + playwright config differs from reference fixture")
	}
	if info, err := os.Lstat(filepath.Join(paths.ConfigDir, "commands")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("commands link missing: %v", err)
	}
	status, err := Status(env, "")
	if err != nil {
		t.Fatal(err)
	}
	wantModules := []string{"safety", "agents", "skill-overrides", "security-commands", "workflow-commands", "formatters", "opencode-go-models", "playwright-mcp"}
	if !reflect.DeepEqual(status.Modules, wantModules) {
		t.Fatalf("status modules = %v, want %v", status.Modules, wantModules)
	}

	if _, err := Install(options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "commands")); !os.IsNotExist(err) {
		t.Fatal("commands link should be removed when switching back to starter")
	}
	status, _ = Status(env, "")
	if !reflect.DeepEqual(status.Modules, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("modules = %v", status.Modules)
	}
}

func TestPresetExpansionDeduplicatesInOrder(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "blood", "opencode-go", "playwright")); err != nil {
		t.Fatal(err)
	}
	state := readStateForTest(t, paths)
	want := []string{
		"safety", "agents", "skill-overrides", "security-commands", "workflow-commands",
		"formatters", "blood-skill", "opencode-go-models", "playwright-mcp",
	}
	if !reflect.DeepEqual(state.Modules, want) {
		t.Fatalf("modules = %v, want %v", state.Modules, want)
	}
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed: %#v %v", doctor.Checks, err)
	}
}

func TestDryRunConflictsAndForce(t *testing.T) {
	_, env, paths := setup(t)
	dryOptions := optionsFor(t, env, "starter")
	dryOptions.DryRun = true
	dry, err := Install(dryOptions)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(dry.Messages, "\n"), "Would link ") {
		t.Fatalf("unexpected dry-run messages: %v", dry.Messages)
	}
	for _, path := range []string{paths.ConfigDir, paths.DataDir, paths.StateDir} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("dry-run created %s", path)
		}
	}

	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "AGENTS.md"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	foreignTarget := filepath.Join(t.TempDir(), "foreign-target.txt")
	if err := os.WriteFile(foreignTarget, []byte("foreign"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreignTarget, filepath.Join(paths.ConfigDir, "opencode.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := Install(optionsFor(t, env, "starter")); err == nil {
		t.Fatal("expected conflict error")
	}
	content, _ := os.ReadFile(filepath.Join(paths.ConfigDir, "AGENTS.md"))
	if string(content) != "keep me" {
		t.Fatal("conflict modified existing file")
	}
	if link, _ := os.Readlink(filepath.Join(paths.ConfigDir, "opencode.json")); link != foreignTarget {
		t.Fatal("conflict modified foreign symlink")
	}

	forceOptions := optionsFor(t, env, "starter")
	forceOptions.Force = true
	if _, err := Install(forceOptions); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("AGENTS.md was not replaced by symlink")
	}
	entries, err := os.ReadDir(paths.ConfigDir)
	if err != nil {
		t.Fatal(err)
	}
	backupCount := 0
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".bak.") {
			backupCount++
			if strings.HasPrefix(entry.Name(), "AGENTS.md.bak.") {
				data, _ := os.ReadFile(filepath.Join(paths.ConfigDir, entry.Name()))
				if string(data) != "keep me" {
					t.Fatal("agent backup content wrong")
				}
			}
			if strings.HasPrefix(entry.Name(), "opencode.json.bak.") {
				link, _ := os.Readlink(filepath.Join(paths.ConfigDir, entry.Name()))
				if link != foreignTarget {
					t.Fatal("symlink backup changed")
				}
			}
		}
	}
	if backupCount != 2 {
		t.Fatalf("expected 2 backups, got %d", backupCount)
	}
}

func TestUninstallOwnership(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	dryMessages, removed, err := Uninstall(UninstallOptions{Env: env, DryRun: true})
	if err != nil || removed != 4 || !strings.Contains(strings.Join(dryMessages, "\n"), "Would remove") {
		t.Fatalf("unexpected dry uninstall: %v %d %v", dryMessages, removed, err)
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal("dry uninstall removed link")
	}
	if err := os.Remove(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.ConfigDir, "AGENTS.md"), []byte("user file"), 0o644); err != nil {
		t.Fatal(err)
	}
	messages, _, err := Uninstall(UninstallOptions{Env: env})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(messages, "\n"), "Skipped") {
		t.Fatalf("expected skipped message: %v", messages)
	}
	content, _ := os.ReadFile(filepath.Join(paths.ConfigDir, "AGENTS.md"))
	if string(content) != "user file" {
		t.Fatal("uninstall removed user file")
	}
	for _, entry := range []string{"opencode.json", "agents", "skills"} {
		if _, err := os.Lstat(filepath.Join(paths.ConfigDir, entry)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", entry)
		}
	}
	if _, err := os.Stat(paths.StateFile); !os.IsNotExist(err) {
		t.Fatal("state file still exists")
	}
	if _, err := os.Stat(paths.ManagedDir); err != nil {
		t.Fatal("managed module data should remain")
	}
	status, _ := Status(env, "")
	if status.Installed {
		t.Fatal("status should report not installed")
	}
}

func TestRefresh(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Refresh(RefreshOptions{Env: env, Assets: os.DirFS(repoRoot(t)), Version: "0.4.0"}); err == nil {
		t.Fatal("expected refresh without state to fail")
	}
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(RefreshOptions{Env: env, Assets: os.DirFS(repoRoot(t)), Version: "0.4.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal("refresh did not restore link")
	}
}

func TestRestartService(t *testing.T) {
	skipPOSIXShellTest(t)
	root, env, _ := setup(t)
	fakeEnv, logPath := fakeOpencode(t, root, env, 0)
	options := optionsFor(t, fakeEnv, "starter")
	options.RestartService = true
	result, err := Install(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "Restarted OpenCode") {
		t.Fatalf("missing restart message: %v", result.Messages)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil || strings.TrimSpace(string(logData)) != "service restart" {
		t.Fatalf("unexpected log: %q %v", logData, err)
	}

	dryOps := optionsFor(t, fakeEnv, "starter")
	dryOps.DryRun = true
	dryOps.RestartService = true
	dry, err := Install(dryOps)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(dry.Messages, "\n"), "Would run: opencode service restart") {
		t.Fatalf("missing dry-run restart message: %v", dry.Messages)
	}

	failRoot, failBase, _ := setup(t)
	failEnv, _ := fakeOpencode(t, failRoot, failBase, 1)
	failOps := optionsFor(t, failEnv, "starter")
	failOps.RestartService = true
	if _, err := Install(failOps); err == nil || !strings.Contains(err.Error(), "opencode service restart failed") {
		t.Fatalf("expected restart failure, got %v", err)
	}

	missingRoot, missingBase, _ := setup(t)
	emptyBin := filepath.Join(missingRoot, "empty-bin")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	missingBase["PATH"] = emptyBin
	missingOps := optionsFor(t, missingBase, "starter")
	missingOps.RestartService = true
	missing, err := Install(missingOps)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(missing.Messages, "\n"), "was not found on PATH") {
		t.Fatalf("missing PATH warning absent: %v", missing.Messages)
	}
}

func TestDoctorSchemaAndBrokenState(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	validSchema := loadedSchemaForTest(map[string]any{"type": "object"})
	okDoctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t), Schema: validSchema, SchemaLabel: "fixture"})
	if err != nil || !okDoctor.OK {
		t.Fatalf("expected doctor ok: %#v %v", okDoctor, err)
	}
	failSchema := loadedSchemaForTest(map[string]any{"type": "object", "required": []any{"definitelyMissing"}})
	failDoctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t), Schema: failSchema, SchemaLabel: "fixture"})
	if err != nil || failDoctor.OK {
		t.Fatalf("expected schema failure: %#v %v", failDoctor, err)
	}
	if err := os.Remove(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	broken, _ := Status(env, "")
	if len(broken.Issues) == 0 {
		t.Fatal("expected status issue")
	}
	doctor, _ := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if doctor.OK {
		t.Fatal("expected doctor failure")
	}
	source := filepath.Join(paths.ManagedDir, "opencode.json")
	if err := os.WriteFile(source, []byte("{ invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, _ = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if doctor.OK {
		t.Fatal("expected invalid JSON doctor failure")
	}
	foundJSONCheck := false
	for _, check := range doctor.Checks {
		if check.Name == "config JSON" && !check.OK {
			foundJSONCheck = true
		}
	}
	if !foundJSONCheck {
		t.Fatalf("config JSON check missing: %#v", doctor.Checks)
	}
}

func TestDoctorDetectsManagedDriftAndUnknownModule(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	managedFile := filepath.Join(paths.ManagedDir, "AGENTS.md")
	if err := os.WriteFile(managedFile, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("expected managed content failure: %#v %v", doctor, err)
	}
	foundManaged := false
	for _, check := range doctor.Checks {
		if check.Name == "managed content" && !check.OK {
			foundManaged = true
		}
	}
	if !foundManaged {
		t.Fatalf("managed content check missing: %#v", doctor.Checks)
	}

	stateData, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(stateData, &state); err != nil {
		t.Fatal(err)
	}
	state.Modules = []string{"legacy-unknown"}
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.StateFile, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("expected unknown module failure: %#v %v", doctor, err)
	}
	foundModules := false
	for _, check := range doctor.Checks {
		if check.Name == "modules" && !check.OK {
			foundModules = true
		}
	}
	if !foundModules {
		t.Fatalf("modules check missing: %#v", doctor.Checks)
	}
}

func TestMalformedStateRejected(t *testing.T) {
	for _, tc := range []struct {
		name       string
		content    func(root string, paths Paths) string
		want       string
		installErr bool
	}{
		{name: "invalid JSON", content: func(string, Paths) string { return "{ invalid" }, want: "invalid state file", installErr: true},
		{name: "missing required fields", content: func(string, Paths) string { return `{"version":2}` }, want: "missing required fields", installErr: true},
		{name: "legacy version 1", content: func(string, Paths) string {
			return `{"version":1,"profile":"default","outputDir":"/tmp/x","links":{}}`
		}, want: "unsupported version 1", installErr: true},
		{name: "relative output dir", content: func(string, Paths) string {
			return `{"version":2,"modules":["starter"],"outputDir":"relative","links":{}}`
		}, want: "outputDir must be absolute", installErr: true},
		{name: "unsupported link entry", content: func(_ string, paths Paths) string {
			return fmt.Sprintf(`{"version":2,"modules":["starter"],"outputDir":%q,"links":{"evil":{"source":%q,"target":%q}}}`,
				paths.ManagedDir, filepath.Join(paths.ManagedDir, "evil"), filepath.Join(paths.ConfigDir, "evil"))
		}, want: "unsupported link entry", installErr: true},
		{name: "link source mismatch", content: func(root string, paths Paths) string {
			return fmt.Sprintf(`{"version":2,"modules":["starter"],"outputDir":%q,"links":{"AGENTS.md":{"source":%q,"target":%q}}}`,
				paths.ManagedDir, filepath.Join(root, "other", "AGENTS.md"), filepath.Join(paths.ConfigDir, "AGENTS.md"))
		}, want: "link source", installErr: true},
		{name: "invalid link target", content: func(_ string, paths Paths) string {
			return fmt.Sprintf(`{"version":2,"modules":["starter"],"outputDir":%q,"links":{"AGENTS.md":{"source":%q,"target":%q}}}`,
				paths.ManagedDir, filepath.Join(paths.ManagedDir, "AGENTS.md"), filepath.Join(paths.ConfigDir, "other"))
		}, want: "invalid link target", installErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, env, paths := setup(t)
			if err := os.MkdirAll(filepath.Dir(paths.StateFile), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(paths.StateFile, []byte(tc.content(root, paths)), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Status(env, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected status error containing %q, got %v", tc.want, err)
			}
			if _, err := Install(optionsFor(t, env, "starter")); (err != nil) != tc.installErr {
				t.Fatalf("install error = %v, want error=%v", err, tc.installErr)
			}
		})
	}
}

func TestInstallWithCustomUserDirectory(t *testing.T) {
	root, env, paths := setup(t)
	userDir := filepath.Join(root, "user-content")
	writeInstallTestFile(t, userDir, "modules/extra/module.json", `{"name":"extra","description":"extra"}`)
	writeInstallTestFile(t, userDir, "modules/extra/config.json", `{"extra":true}`)
	writeInstallTestFile(t, userDir, "modules/extra/files/commands/extra.md", "extra command")
	writeInstallTestFile(t, userDir, "presets/custom.json", `{"name":"custom","modules":["safety","extra"]}`)

	options := optionsFor(t, env, "custom")
	options.UserDir = userDir
	if _, err := Install(options); err != nil {
		t.Fatal(err)
	}
	state := readStateForTest(t, paths)
	if state.UserDir != userDir {
		t.Fatalf("userDir = %q, want %q", state.UserDir, userDir)
	}
	if !reflect.DeepEqual(state.Modules, []string{"safety", "extra"}) {
		t.Fatalf("modules = %v", state.Modules)
	}
	configData, err := os.ReadFile(filepath.Join(state.OutputDir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(configData, &config); err != nil {
		t.Fatal(err)
	}
	if config["extra"] != true {
		t.Fatalf("extra config missing: %v", config)
	}

	// Refresh reuses the recorded user content directory.
	if _, err := Refresh(RefreshOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"}); err != nil {
		t.Fatal(err)
	}
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed after refresh: %#v %v", doctor.Checks, err)
	}

	// Changing a user module creates managed drift until refresh.
	writeInstallTestFile(t, userDir, "modules/extra/config.json", `{"extra":false}`)
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("doctor should detect module drift: %#v %v", doctor, err)
	}
	if _, err := Refresh(RefreshOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"}); err != nil {
		t.Fatal(err)
	}
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed after module refresh: %#v %v", doctor.Checks, err)
	}
	same, err := Diff(DiffOptions{Names: []string{"custom"}, Env: env, Assets: testAssets(t)})
	if err != nil || same.HasDifferences {
		t.Fatalf("diff with recorded user directory = %#v, %v", same, err)
	}
}

func TestInstallUsesDefaultUserDirectory(t *testing.T) {
	root, env, paths := setup(t)
	userRoot := filepath.Join(root, "config", "opencode-kit")
	writeInstallTestFile(t, userRoot, "modules/extra/module.json", `{"name":"extra","description":"extra"}`)
	writeInstallTestFile(t, userRoot, "presets/from-user.json", `{"name":"from-user","modules":["extra"]}`)

	if _, err := Install(optionsFor(t, env, "from-user")); err != nil {
		t.Fatal(err)
	}
	state := readStateForTest(t, paths)
	if state.UserDir != "" {
		t.Fatalf("default user directory should not be recorded as custom userDir: %q", state.UserDir)
	}
	if _, err := os.Stat(filepath.Join(paths.ManagedDir, "opencode.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(RefreshOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"}); err != nil {
		t.Fatal(err)
	}
}

func TestDiff(t *testing.T) {
	root, env, paths := setup(t)
	if _, err := Diff(DiffOptions{Env: env, Assets: testAssets(t)}); err == nil {
		t.Fatal("expected diff without installation to fail")
	}
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	same, err := Diff(DiffOptions{Env: env, Assets: testAssets(t)})
	if err != nil || same.HasDifferences || same.ConfigChanged || len(same.Files) != 0 {
		t.Fatalf("expected no differences: %#v %v", same, err)
	}

	managedAgents := filepath.Join(paths.ManagedDir, "AGENTS.md")
	if err := os.WriteFile(managedAgents, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drifted, err := Diff(DiffOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !drifted.HasDifferences || len(drifted.Files) != 1 || drifted.Files[0].Change != "changed" {
		t.Fatalf("expected changed file diff: %#v %v", drifted, err)
	}

	other, err := Diff(DiffOptions{Names: []string{"opencode-go"}, Env: env, Assets: testAssets(t)})
	if err != nil || !other.HasDifferences || !other.ConfigChanged {
		t.Fatalf("expected opencode-go differences: %#v %v", other, err)
	}
	if !strings.Contains(other.ConfigDiff, "--- current/opencode.json") || !strings.Contains(other.ConfigDiff, "+++ target/opencode.json") {
		t.Fatalf("missing unified diff headers: %s", other.ConfigDiff)
	}
	addedCommands := false
	for _, change := range other.Files {
		if change.Change == "added" && strings.HasPrefix(change.Path, "commands/") {
			addedCommands = true
		}
	}
	if !addedCommands {
		t.Fatalf("expected added command files: %#v", other.Files)
	}
	if len(other.Modules) == 0 || len(other.CurrentModules) == 0 {
		t.Fatalf("expected module metadata in diff result: %#v", other)
	}

	// User directory overrides work for target selections.
	userDir := filepath.Join(root, "user-content")
	writeInstallTestFile(t, userDir, "modules/local/module.json", `{"name":"local","description":"local"}`)
	writeInstallTestFile(t, userDir, "modules/local/config.json", `{"model":"diff-model"}`)
	local, err := Diff(DiffOptions{Names: []string{"local"}, UserDir: userDir, Env: env, Assets: testAssets(t)})
	if err != nil || !local.ConfigChanged || !reflect.DeepEqual(local.Modules, []string{"local"}) {
		t.Fatalf("unexpected local diff: %#v %v", local, err)
	}
}

func TestRepair(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	healthy, err := Repair(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"})
	if err != nil || !healthy.Doctor.OK || healthy.Repaired || len(healthy.Messages) != 0 {
		t.Fatalf("unexpected healthy repair: %#v %v", healthy, err)
	}

	agentsLink := filepath.Join(paths.ConfigDir, "AGENTS.md")
	if err := os.Remove(agentsLink); err != nil {
		t.Fatal(err)
	}
	dryRun, err := Repair(RepairOptions{Env: env, Assets: testAssets(t), DryRun: true, Version: "0.4.0"})
	if err != nil || !dryRun.DryRun || dryRun.Repaired || len(dryRun.Messages) == 0 || dryRun.Doctor.OK {
		t.Fatalf("unexpected dry-run repair: %#v %v", dryRun, err)
	}
	if _, err := os.Lstat(agentsLink); !os.IsNotExist(err) {
		t.Fatal("dry-run repair changed filesystem")
	}

	repaired, err := Repair(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"})
	if err != nil || !repaired.Repaired || !repaired.Doctor.OK {
		t.Fatalf("unexpected repair result: %#v %v", repaired, err)
	}
	if _, err := os.Lstat(agentsLink); err != nil {
		t.Fatalf("repair did not restore link: %v", err)
	}

	managedFile := filepath.Join(paths.ManagedDir, "AGENTS.md")
	if err := os.WriteFile(managedFile, []byte("corrupted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repaired, err = Repair(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"})
	if err != nil || !repaired.Repaired || !repaired.Doctor.OK {
		t.Fatalf("unexpected content repair result: %#v %v", repaired, err)
	}
	data, err := os.ReadFile(managedFile)
	if err != nil || string(data) == "corrupted\n" {
		t.Fatalf("managed content was not repaired: %q %v", data, err)
	}

	schema := loadedSchemaForTest(map[string]any{"type": "object", "required": []any{"definitelyMissing"}})
	schemaRepair, err := Repair(RepairOptions{
		Env: env, Assets: testAssets(t), Schema: schema, SchemaLabel: "fixture", Version: "0.4.0",
	})
	if err != nil || schemaRepair.Doctor.OK || schemaRepair.Repaired {
		t.Fatalf("schema-only failure should not be marked repaired: %#v %v", schemaRepair, err)
	}

	if err := os.Remove(agentsLink); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agentsLink, []byte("user file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Repair(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.4.0"}); err == nil {
		t.Fatal("repair should refuse to overwrite a non-owned file")
	}
	data, err = os.ReadFile(agentsLink)
	if err != nil || string(data) != "user file" {
		t.Fatalf("repair modified non-owned file: %q %v", data, err)
	}
}

func TestUninstallPurge(t *testing.T) {
	root, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	userRoot := filepath.Join(root, "config", "opencode-kit")
	writeInstallTestFile(t, userRoot, "modules/local/module.json", `{"name":"local","description":"local"}`)
	writeInstallTestFile(t, userRoot, "presets/local.json", `{"name":"local","modules":["local"]}`)

	dryMessages, _, err := Uninstall(UninstallOptions{Env: env, Purge: true, DryRun: true})
	if err != nil || !strings.Contains(strings.Join(dryMessages, "\n"), "Would remove managed module data") {
		t.Fatalf("unexpected purge dry-run: %v %v", dryMessages, err)
	}
	if _, err := os.Stat(paths.ManagedDir); err != nil {
		t.Fatal("purge dry-run removed managed data")
	}
	if _, err := os.Stat(paths.StateFile); err != nil {
		t.Fatal("purge dry-run removed state")
	}

	messages, _, err := Uninstall(UninstallOptions{Env: env, Purge: true})
	if err != nil || !strings.Contains(strings.Join(messages, "\n"), "Removed managed module data") {
		t.Fatalf("unexpected purge: %v %v", messages, err)
	}
	if _, err := os.Stat(paths.ManagedDir); !os.IsNotExist(err) {
		t.Fatalf("managed data still exists: %v", err)
	}
	if _, err := os.Stat(paths.DataDir); !os.IsNotExist(err) {
		t.Fatalf("data directory still exists: %v", err)
	}
	if _, err := os.Stat(paths.StateFile); !os.IsNotExist(err) {
		t.Fatalf("state file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(userRoot, "modules", "local", "module.json")); err != nil {
		t.Fatalf("purge removed user content: %v", err)
	}
}

func TestInstallRejectsEmptySelection(t *testing.T) {
	_, env, _ := setup(t)
	if _, err := Install(InstallOptions{Assets: testAssets(t), Env: env}); err == nil {
		t.Fatal("expected empty selection error")
	}
}

func TestAutoRestartFailureWarns(t *testing.T) {
	skipPOSIXShellTest(t)
	root, env, _ := setup(t)
	runningEnv, logPath := fakeOpencodeService(t, root, env, 0, "http://127.0.0.1:4096", 1)
	result, err := Install(optionsFor(t, runningEnv, "starter"))
	if err != nil {
		t.Fatalf("auto restart failure should warn, not fail install: %v", err)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "Warning: could not restart OpenCode's background service") {
		t.Fatalf("missing auto restart warning: %v", result.Messages)
	}
	logData, _ := os.ReadFile(logPath)
	if !strings.Contains(string(logData), "service restart") {
		t.Fatalf("auto restart was not attempted: %q", logData)
	}
}
func fakeOpencodeService(t *testing.T, root string, env Env, statusExit int, statusOutput string, restartExit int) (Env, string) {
	t.Helper()
	bin := filepath.Join(root, "service-bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "opencode-service.log")
	script := filepath.Join(bin, "opencode")
	content := "#!/bin/sh\n" +
		"printf '%s\\n' \"$*\" >> \"$FAKE_OPENCODE_LOG\"\n" +
		"if [ \"$1\" = \"service\" ] && [ \"$2\" = \"status\" ]; then\n" +
		"  printf '%s\\n' \"" + statusOutput + "\"\n" +
		"  exit " + string(rune('0'+statusExit)) + "\n" +
		"fi\n" +
		"exit " + string(rune('0'+restartExit)) + "\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeEnv := copyEnv()
	for key, value := range env {
		fakeEnv[key] = value
	}
	fakeEnv["PATH"] = bin + string(os.PathListSeparator) + env["PATH"]
	fakeEnv["FAKE_OPENCODE_LOG"] = logPath
	return fakeEnv, logPath
}

func TestAutoRestartService(t *testing.T) {
	skipPOSIXShellTest(t)
	root, env, _ := setup(t)
	runningEnv, logPath := fakeOpencodeService(t, root, env, 0, "http://127.0.0.1:4096", 0)
	result, err := Install(optionsFor(t, runningEnv, "starter"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "Restarted OpenCode") {
		t.Fatalf("missing auto restart message: %v", result.Messages)
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "service status") || !strings.Contains(logText, "service restart") {
		t.Fatalf("unexpected service log: %q", logText)
	}

	// Dry-run reports the planned restart without calling restart.
	dryLog := filepath.Join(root, "dry-run.log")
	dryEnv := copyEnv()
	for key, value := range runningEnv {
		dryEnv[key] = value
	}
	dryEnv["FAKE_OPENCODE_LOG"] = dryLog
	dryOps := optionsFor(t, dryEnv, "starter")
	dryOps.DryRun = true
	dry, err := Install(dryOps)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(dry.Messages, "\n"), "Would run: opencode service restart") {
		t.Fatalf("missing dry-run restart message: %v", dry.Messages)
	}
	dryData, _ := os.ReadFile(dryLog)
	if strings.Contains(string(dryData), "service restart") {
		t.Fatalf("dry-run called service restart: %q", dryData)
	}
}

func TestAutoRestartSkipsStoppedServiceAndOptOut(t *testing.T) {
	skipPOSIXShellTest(t)
	root, env, _ := setup(t)
	stoppedEnv, logPath := fakeOpencodeService(t, root, env, 1, "", 0)
	result, err := Install(optionsFor(t, stoppedEnv, "starter"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "not running") {
		t.Fatalf("missing stopped-service reminder: %v", result.Messages)
	}
	logData, _ := os.ReadFile(logPath)
	if strings.Contains(string(logData), "service restart") {
		t.Fatalf("stopped service should not be restarted: %q", logData)
	}

	optOutRoot, optOutEnv, _ := setup(t)
	runningEnv, optOutLog := fakeOpencodeService(t, optOutRoot, optOutEnv, 0, "http://127.0.0.1:4096", 0)
	options := optionsFor(t, runningEnv, "starter")
	options.NoRestartService = true
	result, err = Install(options)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(result.Messages, "\n"), "Restarted OpenCode") {
		t.Fatalf("opt-out restarted service: %v", result.Messages)
	}
	if data, err := os.ReadFile(optOutLog); err == nil && len(data) > 0 {
		t.Fatalf("opt-out invoked opencode: %q", data)
	}
}

func TestInstallDryRunPreview(t *testing.T) {
	_, env, paths := setup(t)
	dryOps := optionsFor(t, env, "starter")
	dryOps.DryRun = true
	fresh, err := Install(dryOps)
	if err != nil {
		t.Fatal(err)
	}
	freshText := strings.Join(fresh.Messages, "\n")
	if !strings.Contains(freshText, "Resolved modules: safety, agents, skill-overrides") {
		t.Fatalf("missing resolved modules: %v", fresh.Messages)
	}
	if !strings.Contains(freshText, "Would create managed tree") {
		t.Fatalf("missing managed tree preview: %v", fresh.Messages)
	}
	if _, err := os.Stat(paths.ManagedDir); !os.IsNotExist(err) {
		t.Fatal("dry-run created managed tree")
	}

	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	preview := optionsFor(t, env, "opencode-go")
	preview.DryRun = true
	result, err := Install(preview)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(result.Messages, "\n")
	if !strings.Contains(text, "Resolved modules:") || !strings.Contains(text, "--- current/opencode.json") {
		t.Fatalf("missing config preview: %v", result.Messages)
	}
	if !strings.Contains(text, "commands/commit.md") {
		t.Fatalf("missing added file preview: %v", result.Messages)
	}

	managedAgents := filepath.Join(paths.ManagedDir, "AGENTS.md")
	if err := os.WriteFile(managedAgents, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	current := optionsFor(t, env, "starter")
	current.DryRun = true
	result, err = Install(current)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Messages, "\n"), "~ AGENTS.md (changed)") {
		t.Fatalf("missing file change preview: %v", result.Messages)
	}
}

func TestDoctorValidatesUserContent(t *testing.T) {
	root, env, _ := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("expected healthy doctor: %#v %v", doctor.Checks, err)
	}
	userRoot := filepath.Join(root, "config", "opencode-kit")

	writeInstallTestFile(t, userRoot, "modules/bad/module.json", `{"name":"wrong"}`)
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("expected invalid user module failure: %#v %v", doctor.Checks, err)
	}
	if !hasFailedCheck(doctor.Checks, "content registry") {
		t.Fatalf("missing content registry failure: %#v", doctor.Checks)
	}
	if err := os.RemoveAll(filepath.Join(userRoot, "modules", "bad")); err != nil {
		t.Fatal(err)
	}

	writeInstallTestFile(t, userRoot, "presets/broken.json", `{"name":"broken","modules":["missing-module"]}`)
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("expected broken preset failure: %#v %v", doctor.Checks, err)
	}
	if !hasFailedCheck(doctor.Checks, "content registry") {
		t.Fatalf("missing broken preset failure: %#v", doctor.Checks)
	}
	if err := os.Remove(filepath.Join(userRoot, "presets", "broken.json")); err != nil {
		t.Fatal(err)
	}

	writeInstallTestFile(t, userRoot, "modules/safety/module.json", `{"name":"safety","description":"custom safety override"}`)
	writeInstallTestFile(t, userRoot, "presets/starter.json", `{"name":"starter","modules":["safety"]}`)
	doctor, err = Doctor(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range doctor.Checks {
		if check.Name == "content registry" && !check.OK {
			t.Fatalf("unexpected content registry failure: %#v", doctor.Checks)
		}
	}
	foundOverrides := false
	for _, check := range doctor.Checks {
		if check.Name == "user overrides" && strings.Contains(check.Detail, "module:safety") && strings.Contains(check.Detail, "preset:starter") {
			foundOverrides = true
		}
	}
	if !foundOverrides {
		t.Fatalf("missing override detail: %#v", doctor.Checks)
	}
}

func hasFailedCheck(checks []DoctorCheck, name string) bool {
	for _, check := range checks {
		if check.Name == name && !check.OK {
			return true
		}
	}
	return false
}

func TestStatusDetails(t *testing.T) {
	root, env, _ := setup(t)
	userDir := filepath.Join(root, "user-content")
	writeInstallTestFile(t, userDir, "modules/safety/module.json", `{"name":"safety","description":"custom safety"}`)
	writeInstallTestFile(t, userDir, "presets/custom-preset.json", `{"name":"custom-preset","modules":["safety","agents","skill-overrides"]}`)
	options := optionsFor(t, env, "custom-preset")
	options.UserDir = userDir
	if _, err := Install(options); err != nil {
		t.Fatal(err)
	}
	status, err := StatusWithAssets(env, "", testAssets(t))
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed || status.UserDir != userDir {
		t.Fatalf("unexpected status: %#v", status)
	}
	if !reflect.DeepEqual(status.Modules, []string{"safety", "agents", "skill-overrides"}) {
		t.Fatalf("modules = %v", status.Modules)
	}
	// built-in starter plus the user preset both resolve to the installed list.
	if !reflect.DeepEqual(status.Presets, []string{"starter", "custom-preset"}) {
		t.Fatalf("presets = %v", status.Presets)
	}
	if !reflect.DeepEqual(status.Overrides, []string{"module:safety"}) {
		t.Fatalf("overrides = %v", status.Overrides)
	}
}

func TestDoctorReportsMissingUserDirOnce(t *testing.T) {
	root, env, _ := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "missing-user-dir")
	doctor, err := Doctor(DoctorOptions{Env: env, Assets: testAssets(t), UserDir: missing})
	if err != nil || doctor.OK {
		t.Fatalf("expected doctor failure: %#v %v", doctor.Checks, err)
	}
	count := 0
	for _, check := range doctor.Checks {
		if check.Name == "user directory" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("user directory check count = %d, want 1: %#v", count, doctor.Checks)
	}
}

func TestStateJSONContract(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := Install(optionsFor(t, env, "starter")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"version", "modules", "outputDir", "packageVersion", "installedAt", "updatedAt", "links"} {
		if _, ok := state[key]; !ok {
			t.Fatalf("state JSON missing %q: %s", key, data)
		}
	}
	links, ok := state["links"].(map[string]any)
	if !ok {
		t.Fatalf("links is not an object: %s", data)
	}
	link, ok := links["AGENTS.md"].(map[string]any)
	if !ok {
		t.Fatalf("AGENTS.md link missing: %s", data)
	}
	for _, key := range []string{"source", "target", "updatedAt"} {
		if _, ok := link[key]; !ok {
			t.Fatalf("state link JSON missing %q: %v", key, link)
		}
	}
}
