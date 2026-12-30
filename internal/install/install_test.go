package install

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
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
	if err := os.MkdirAll(env["HOME"], 0o755); err != nil {
		t.Fatal(err)
	}
	paths, err := ResolvePaths(env, "")
	if err != nil {
		t.Fatal(err)
	}
	return root, env, paths
}

func optionsFor(t *testing.T, env Env, profile string) InstallOptions {
	t.Helper()
	return InstallOptions{Profile: profile, Assets: os.DirFS(repoRoot(t)), Env: env, Version: "0.1.0"}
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
	content := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >> \"$FAKE_OPENCODE_LOG\"\nexit " + string(rune('0'+exitCode)) + "\n"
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

func TestFreshInstallAndDoctor(t *testing.T) {
	_, env, paths := setup(t)
	options := optionsFor(t, env, "default")
	result, err := InstallProfile(options)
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
		if link != filepath.Join(paths.ProfilesDir, "default", entry) {
			t.Fatalf("%s -> %s", target, link)
		}
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "commands")); !os.IsNotExist(err) {
		t.Fatal("default profile should not link commands")
	}
	if _, err := os.Stat(paths.StateFile); err != nil {
		t.Fatal(err)
	}

	status, err := StatusProfile(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed || status.Profile != "default" || len(status.Issues) != 0 {
		t.Fatalf("unexpected status: %#v", status)
	}
	for _, entry := range status.Entries {
		if entry.Status != "ok" {
			t.Fatalf("entry not ok: %#v", entry)
		}
	}
	doctor, err := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil {
		t.Fatal(err)
	}
	if !doctor.OK {
		t.Fatalf("doctor failed: %#v", doctor.Checks)
	}
}

func TestReinstallAndProfileSwitching(t *testing.T) {
	_, env, paths := setup(t)
	options := optionsFor(t, env, "default")
	if _, err := InstallProfile(options); err != nil {
		t.Fatal(err)
	}
	firstStateData, _ := os.ReadFile(paths.StateFile)
	var first State
	if err := json.Unmarshal(firstStateData, &first); err != nil {
		t.Fatal(err)
	}
	rerun, err := InstallProfile(options)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(rerun.Messages, "\n"), "already installed and up to date") {
		t.Fatalf("expected idempotent message: %v", rerun.Messages)
	}
	secondStateData, _ := os.ReadFile(paths.StateFile)
	var second State
	if err := json.Unmarshal(secondStateData, &second); err != nil {
		t.Fatal(err)
	}
	if second.InstalledAt != first.InstalledAt {
		t.Fatal("installedAt should be preserved")
	}

	maintainerOptions := optionsFor(t, env, "maintainer")
	if _, err := InstallProfile(maintainerOptions); err != nil {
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
	fixtureData, _ := os.ReadFile(filepath.Join(repoRoot(t), "testdata", "maintainer-config.json"))
	if err := json.Unmarshal(fixtureData, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("maintainer config differs from reference fixture")
	}
	if info, err := os.Lstat(filepath.Join(paths.ConfigDir, "commands")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("commands link missing: %v", err)
	}
	status, err := StatusProfile(env, "")
	if err != nil || status.Profile != "maintainer" {
		t.Fatalf("unexpected status: %#v %v", status, err)
	}

	if _, err := InstallProfile(options); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "commands")); !os.IsNotExist(err) {
		t.Fatal("commands link should be removed when switching back to default")
	}
	status, _ = StatusProfile(env, "")
	if status.Profile != "default" {
		t.Fatalf("profile = %s", status.Profile)
	}
}

func TestDryRunConflictsAndForce(t *testing.T) {
	_, env, paths := setup(t)
	dryOptions := optionsFor(t, env, "default")
	dryOptions.DryRun = true
	dry, err := InstallProfile(dryOptions)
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
	if err := os.Symlink("/etc/hosts", filepath.Join(paths.ConfigDir, "opencode.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallProfile(optionsFor(t, env, "default")); err == nil {
		t.Fatal("expected conflict error")
	}
	content, _ := os.ReadFile(filepath.Join(paths.ConfigDir, "AGENTS.md"))
	if string(content) != "keep me" {
		t.Fatal("conflict modified existing file")
	}
	if link, _ := os.Readlink(filepath.Join(paths.ConfigDir, "opencode.json")); link != "/etc/hosts" {
		t.Fatal("conflict modified foreign symlink")
	}

	forceOptions := optionsFor(t, env, "default")
	forceOptions.Force = true
	if _, err := InstallProfile(forceOptions); err != nil {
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
				if link != "/etc/hosts" {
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
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	dryMessages, removed, err := UninstallProfile(UninstallOptions{Env: env, DryRun: true})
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
	messages, _, err := UninstallProfile(UninstallOptions{Env: env})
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
	if _, err := os.Stat(filepath.Join(paths.ProfilesDir, "default")); err != nil {
		t.Fatal("managed profile data should remain")
	}
	status, _ := StatusProfile(env, "")
	if status.Installed {
		t.Fatal("status should report not installed")
	}
}

func TestRefresh(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := RefreshProfile(RefreshOptions{Env: env, Assets: os.DirFS(repoRoot(t)), Version: "0.1.0"}); err == nil {
		t.Fatal("expected refresh without state to fail")
	}
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshProfile(RefreshOptions{Env: env, Assets: os.DirFS(repoRoot(t)), Version: "0.1.0"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal("refresh did not restore link")
	}
}

func TestRestartService(t *testing.T) {
	root, env, _ := setup(t)
	fakeEnv, logPath := fakeOpencode(t, root, env, 0)
	options := optionsFor(t, fakeEnv, "default")
	options.RestartService = true
	result, err := InstallProfile(options)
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

	dryOps := optionsFor(t, fakeEnv, "default")
	dryOps.DryRun = true
	dryOps.RestartService = true
	dry, err := InstallProfile(dryOps)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(dry.Messages, "\n"), "Would run: opencode service restart") {
		t.Fatalf("missing dry-run restart message: %v", dry.Messages)
	}

	failRoot, failBase, _ := setup(t)
	failEnv, _ := fakeOpencode(t, failRoot, failBase, 1)
	failOps := optionsFor(t, failEnv, "default")
	failOps.RestartService = true
	if _, err := InstallProfile(failOps); err == nil || !strings.Contains(err.Error(), "opencode service restart failed") {
		t.Fatalf("expected restart failure, got %v", err)
	}

	missingRoot, missingBase, _ := setup(t)
	emptyBin := filepath.Join(missingRoot, "empty-bin")
	if err := os.MkdirAll(emptyBin, 0o755); err != nil {
		t.Fatal(err)
	}
	missingBase["PATH"] = emptyBin
	missingOps := optionsFor(t, missingBase, "default")
	missingOps.RestartService = true
	missing, err := InstallProfile(missingOps)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(missing.Messages, "\n"), "was not found on PATH") {
		t.Fatalf("missing PATH warning absent: %v", missing.Messages)
	}
}

func TestDoctorSchemaAndBrokenState(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	validSchema := loadedSchemaForTest(map[string]any{"type": "object"})
	okDoctor, err := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t), Schema: validSchema, SchemaLabel: "fixture"})
	if err != nil || !okDoctor.OK {
		t.Fatalf("expected doctor ok: %#v %v", okDoctor, err)
	}
	failSchema := loadedSchemaForTest(map[string]any{"type": "object", "required": []any{"definitelyMissing"}})
	failDoctor, err := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t), Schema: failSchema, SchemaLabel: "fixture"})
	if err != nil || failDoctor.OK {
		t.Fatalf("expected schema failure: %#v %v", failDoctor, err)
	}
	if err := os.Remove(filepath.Join(paths.ConfigDir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	broken, _ := StatusProfile(env, "")
	if len(broken.Issues) == 0 {
		t.Fatal("expected status issue")
	}
	doctor, _ := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if doctor.OK {
		t.Fatal("expected doctor failure")
	}
	source := filepath.Join(paths.ProfilesDir, "default", "opencode.json")
	if err := os.Chmod(source, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("{ invalid"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, _ = DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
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

func TestDoctorDetectsManagedDriftAndUnknownProfile(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	managedFile := filepath.Join(paths.ProfilesDir, "default", "AGENTS.md")
	if err := os.WriteFile(managedFile, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, err := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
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

	// Rewrite state to reference a profile no longer shipped by the binary.
	stateData, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(stateData, &state); err != nil {
		t.Fatal(err)
	}
	state.Profile = "legacy-unknown"
	encoded, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.StateFile, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	doctor, err = DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("expected unknown profile failure: %#v %v", doctor, err)
	}
	foundProfile := false
	for _, check := range doctor.Checks {
		if check.Name == "profile" && !check.OK {
			foundProfile = true
		}
	}
	if !foundProfile {
		t.Fatalf("profile check missing: %#v", doctor.Checks)
	}
}

func TestMalformedStateRejected(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{name: "invalid JSON", content: "{ invalid"},
		{name: "missing required fields", content: `{"version":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, env, paths := setup(t)
			if err := os.MkdirAll(filepath.Dir(paths.StateFile), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(paths.StateFile, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := StatusProfile(env, ""); err == nil {
				t.Fatal("expected status error")
			}
			if _, err := InstallProfile(optionsFor(t, env, "default")); err == nil {
				t.Fatal("expected install error")
			}
		})
	}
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

func TestInstallWithCustomAssetsAndOverlays(t *testing.T) {
	root, env, paths := setup(t)
	assetsDir := filepath.Join(root, "user-assets")
	writeInstallTestFile(t, assetsDir, "components/extra/component.json", `{"name":"extra","description":"extra"}`)
	writeInstallTestFile(t, assetsDir, "components/extra/config.json", `{"extra":true}`)
	writeInstallTestFile(t, assetsDir, "components/extra/files/commands/extra.md", "extra command")
	writeInstallTestFile(t, assetsDir, "profiles/custom/profile.json", `{"name":"custom","extends":"default","components":["extra"]}`)
	overlay := filepath.Join(root, "overlay.jsonc")
	writeInstallTestFile(t, root, "overlay.jsonc", `{"model":"local-model","extra":{"fromOverlay":true}}`)

	options := optionsFor(t, env, "custom")
	options.AssetsDir = assetsDir
	options.Overlays = []string{overlay}
	if _, err := InstallProfile(options); err != nil {
		t.Fatal(err)
	}
	stateData, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(stateData, &state); err != nil {
		t.Fatal(err)
	}
	if state.AssetsDir != assetsDir {
		t.Fatalf("assetsDir = %q, want %q", state.AssetsDir, assetsDir)
	}
	if !reflect.DeepEqual(state.Overlays, []string{overlay}) {
		t.Fatalf("overlays = %v, want [%s]", state.Overlays, overlay)
	}
	configData, err := os.ReadFile(filepath.Join(state.OutputDir, "opencode.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(configData, &config); err != nil {
		t.Fatal(err)
	}
	if config["model"] != "local-model" {
		t.Fatalf("model = %#v", config["model"])
	}
	if _, ok := config["extra"]; !ok {
		t.Fatalf("extra config missing: %v", config)
	}

	// Refresh reuses the recorded assets dir and overlays.
	if _, err := RefreshProfile(RefreshOptions{
		Env:     env,
		Assets:  os.DirFS(repoRoot(t)),
		Version: "0.3.0",
	}); err != nil {
		t.Fatal(err)
	}
	doctor, err := DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed after refresh: %#v %v", doctor, err)
	}
	foundOverlayCheck := false
	for _, check := range doctor.Checks {
		if check.Name == "overlays" && check.OK {
			foundOverlayCheck = true
		}
	}
	if !foundOverlayCheck {
		t.Fatalf("overlays doctor check missing: %#v", doctor.Checks)
	}

	// Changing an overlay file creates managed drift until refresh.
	writeInstallTestFile(t, root, "overlay.jsonc", `{"model":"changed-model"}`)
	doctor, err = DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || doctor.OK {
		t.Fatalf("doctor should detect overlay drift: %#v %v", doctor, err)
	}
	if _, err := RefreshProfile(RefreshOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"}); err != nil {
		t.Fatal(err)
	}
	doctor, err = DoctorProfile(DoctorOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !doctor.OK {
		t.Fatalf("doctor failed after overlay refresh: %#v %v", doctor, err)
	}
}

func TestInstallUsesDefaultUserAssets(t *testing.T) {
	root, env, paths := setup(t)
	userAssets := filepath.Join(root, "config", "opencode-kit")
	writeInstallTestFile(t, userAssets, "components/extra/component.json", `{"name":"extra","description":"extra"}`)
	writeInstallTestFile(t, userAssets, "profiles/from-user/profile.json", `{"name":"from-user","components":["extra"]}`)

	options := optionsFor(t, env, "from-user")
	if _, err := InstallProfile(options); err != nil {
		t.Fatal(err)
	}
	stateData, err := os.ReadFile(paths.StateFile)
	if err != nil {
		t.Fatal(err)
	}
	var state State
	if err := json.Unmarshal(stateData, &state); err != nil {
		t.Fatal(err)
	}
	if state.AssetsDir != "" {
		t.Fatalf("default user assets should not be recorded as custom assetsDir: %q", state.AssetsDir)
	}
	if _, err := os.Stat(filepath.Join(paths.ProfilesDir, "from-user", "opencode.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshProfile(RefreshOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"}); err != nil {
		t.Fatal(err)
	}
}

func TestDiffProfile(t *testing.T) {
	root, env, paths := setup(t)
	if _, err := DiffProfile(DiffOptions{Env: env, Assets: testAssets(t)}); err == nil {
		t.Fatal("expected diff without installation to fail")
	}
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	same, err := DiffProfile(DiffOptions{Env: env, Assets: testAssets(t)})
	if err != nil || same.HasDifferences || same.ConfigChanged || len(same.Files) != 0 {
		t.Fatalf("expected no differences: %#v %v", same, err)
	}

	// Active profile resolution differs when a managed file is modified.
	managedAgents := filepath.Join(paths.ProfilesDir, "default", "AGENTS.md")
	if err := os.WriteFile(managedAgents, []byte("modified\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	drifted, err := DiffProfile(DiffOptions{Env: env, Assets: testAssets(t)})
	if err != nil || !drifted.HasDifferences || len(drifted.Files) != 1 || drifted.Files[0].Change != "changed" {
		t.Fatalf("expected changed file diff: %#v %v", drifted, err)
	}

	// Switch/compare against maintainer profile: commands are added and config changes.
	other, err := DiffProfile(DiffOptions{Profile: "maintainer", Env: env, Assets: testAssets(t)})
	if err != nil || !other.HasDifferences || !other.ConfigChanged {
		t.Fatalf("expected maintainer differences: %#v %v", other, err)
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

	overlay := filepath.Join(root, "overlay.jsonc")
	writeInstallTestFile(t, root, "overlay.jsonc", `{"model":"diff-model"}`)
	overlaid, err := DiffProfile(DiffOptions{Profile: "maintainer", Overlays: []string{overlay}, Env: env, Assets: testAssets(t)})
	if err != nil || !overlaid.ConfigChanged {
		t.Fatalf("expected overlay config diff: %#v %v", overlaid, err)
	}
}

func TestRepairProfile(t *testing.T) {
	_, env, paths := setup(t)
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	healthy, err := RepairProfile(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"})
	if err != nil || !healthy.Doctor.OK || healthy.Repaired || len(healthy.Messages) != 0 {
		t.Fatalf("unexpected healthy repair: %#v %v", healthy, err)
	}

	agentsLink := filepath.Join(paths.ConfigDir, "AGENTS.md")
	if err := os.Remove(agentsLink); err != nil {
		t.Fatal(err)
	}
	dryRun, err := RepairProfile(RepairOptions{Env: env, Assets: testAssets(t), DryRun: true, Version: "0.3.0"})
	if err != nil || !dryRun.DryRun || dryRun.Repaired || len(dryRun.Messages) == 0 || dryRun.Doctor.OK {
		t.Fatalf("unexpected dry-run repair: %#v %v", dryRun, err)
	}
	if _, err := os.Lstat(agentsLink); !os.IsNotExist(err) {
		t.Fatal("dry-run repair changed filesystem")
	}

	repaired, err := RepairProfile(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"})
	if err != nil || !repaired.Repaired || !repaired.Doctor.OK {
		t.Fatalf("unexpected repair result: %#v %v", repaired, err)
	}
	if _, err := os.Lstat(agentsLink); err != nil {
		t.Fatalf("repair did not restore link: %v", err)
	}

	managedFile := filepath.Join(paths.ProfilesDir, "default", "AGENTS.md")
	if err := os.WriteFile(managedFile, []byte("corrupted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repaired, err = RepairProfile(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"})
	if err != nil || !repaired.Repaired || !repaired.Doctor.OK {
		t.Fatalf("unexpected content repair result: %#v %v", repaired, err)
	}
	data, err := os.ReadFile(managedFile)
	if err != nil || string(data) == "corrupted\n" {
		t.Fatalf("managed content was not repaired: %q %v", data, err)
	}

	schema := loadedSchemaForTest(map[string]any{"type": "object", "required": []any{"definitelyMissing"}})
	schemaRepair, err := RepairProfile(RepairOptions{
		Env: env, Assets: testAssets(t), Schema: schema, SchemaLabel: "fixture", Version: "0.3.0",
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
	if _, err := RepairProfile(RepairOptions{Env: env, Assets: testAssets(t), Version: "0.3.0"}); err == nil {
		t.Fatal("repair should refuse to overwrite a non-owned file")
	}
	data, err = os.ReadFile(agentsLink)
	if err != nil || string(data) != "user file" {
		t.Fatalf("repair modified non-owned file: %q %v", data, err)
	}
}

func TestUninstallPurge(t *testing.T) {
	root, env, paths := setup(t)
	if _, err := InstallProfile(optionsFor(t, env, "default")); err != nil {
		t.Fatal(err)
	}
	userAssets := filepath.Join(root, "config", "opencode-kit")
	writeInstallTestFile(t, userAssets, "profiles/custom/profile.json", `{"name":"custom"}`)

	dryMessages, _, err := UninstallProfile(UninstallOptions{Env: env, Purge: true, DryRun: true})
	if err != nil || !strings.Contains(strings.Join(dryMessages, "\n"), "Would remove managed profile data") {
		t.Fatalf("unexpected purge dry-run: %v %v", dryMessages, err)
	}
	if _, err := os.Stat(paths.ProfilesDir); err != nil {
		t.Fatal("purge dry-run removed managed data")
	}
	if _, err := os.Stat(paths.StateFile); err != nil {
		t.Fatal("purge dry-run removed state")
	}

	messages, _, err := UninstallProfile(UninstallOptions{Env: env, Purge: true})
	if err != nil || !strings.Contains(strings.Join(messages, "\n"), "Removed managed profile data") {
		t.Fatalf("unexpected purge: %v %v", messages, err)
	}
	if _, err := os.Stat(paths.ProfilesDir); !os.IsNotExist(err) {
		t.Fatalf("profiles data still exists: %v", err)
	}
	if _, err := os.Stat(paths.DataDir); !os.IsNotExist(err) {
		t.Fatalf("managed data directory still exists: %v", err)
	}
	if _, err := os.Stat(paths.StateFile); !os.IsNotExist(err) {
		t.Fatalf("state file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(userAssets, "profiles", "custom", "profile.json")); err != nil {
		t.Fatalf("purge removed user assets: %v", err)
	}
}
