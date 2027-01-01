package install

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/jsonc"
	"github.com/cggherasim/opencode-kit/internal/schema"
)

type StateLink struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	UpdatedAt string `json:"updatedAt"`
}

type State struct {
	Version        int                  `json:"version"`
	Modules        []string             `json:"modules"`
	OutputDir      string               `json:"outputDir"`
	PackageVersion string               `json:"packageVersion"`
	InstalledAt    string               `json:"installedAt"`
	UpdatedAt      string               `json:"updatedAt"`
	UserDir        string               `json:"userDir,omitempty"`
	Links          map[string]StateLink `json:"links"`
}

type InstallOptions struct {
	Names            []string
	Modules          []string
	Force            bool
	DryRun           bool
	RestartService   bool
	NoRestartService bool
	ConfigDir        string
	Assets           fs.FS
	UserDir          string
	Env              Env
	Version          string
}

type InstallResult struct {
	Messages  []string
	OutputDir string
	ConfigDir string
}

type RefreshOptions struct {
	DryRun           bool
	RestartService   bool
	NoRestartService bool
	ConfigDir        string
	Assets           fs.FS
	UserDir          string
	Env              Env
	Version          string
}

type actionKind int

const (
	actionUnchanged actionKind = iota
	actionLink
	actionReplaceOwned
	actionBackupLink
	actionRemoveOwned
	actionSkipRemove
)

type planAction struct {
	kind   actionKind
	entry  string
	source string
	target string
	backup string
	reason string
}

func lstat(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return info, err
}

func readlink(path string) (string, bool) {
	value, err := os.Readlink(path)
	if err != nil {
		return "", false
	}
	return value, true
}

func timestampSlug() string {
	return time.Now().UTC().Format("20060102T150405Z")
}

func uniqueBackupPath(target string) string {
	base := target + ".bak." + timestampSlug()
	candidate := base
	for index := 1; ; index++ {
		if info, err := lstat(candidate); err == nil && info == nil {
			return candidate
		}
		candidate = fmt.Sprintf("%s.%d", base, index)
	}
}

func createSymlink(source, target string) error {
	if err := os.Symlink(source, target); err != nil {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("create symlink %s -> %s: %w (Windows requires Developer Mode or administrator privileges for symlinks)", target, source, err)
		}
		return err
	}
	return nil
}

func modePermMatches(actual, expected fs.FileMode) bool {
	if runtime.GOOS == "windows" {
		// Windows file modes do not represent POSIX permission bits.
		return true
	}
	return actual.Perm() == expected.Perm()
}

func readState(stateFile string) (*State, error) {
	data, err := os.ReadFile(stateFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("invalid state file %s: %w", stateFile, err)
	}
	if state.Version != 2 {
		return nil, fmt.Errorf("invalid state file %s: unsupported version %d", stateFile, state.Version)
	}
	if len(state.Modules) == 0 || state.OutputDir == "" || state.Links == nil {
		return nil, fmt.Errorf("invalid state file %s: missing required fields", stateFile)
	}
	if !filepath.IsAbs(state.OutputDir) {
		return nil, fmt.Errorf("invalid state file %s: outputDir must be absolute", stateFile)
	}
	for entry, link := range state.Links {
		if !isManagedEntry(entry) {
			return nil, fmt.Errorf("invalid state file %s: unsupported link entry %q", stateFile, entry)
		}
		expectedSource := filepath.Join(state.OutputDir, entry)
		if !filepath.IsAbs(link.Source) || filepath.Clean(link.Source) != expectedSource {
			return nil, fmt.Errorf("invalid state file %s: link source for %s does not match managed output", stateFile, entry)
		}
		if !filepath.IsAbs(link.Target) || filepath.Base(filepath.Clean(link.Target)) != entry {
			return nil, fmt.Errorf("invalid state file %s: invalid link target for %s", stateFile, entry)
		}
	}
	return &state, nil
}

func isManagedEntry(entry string) bool {
	for _, candidate := range assets.ManagedEntries {
		if entry == candidate {
			return true
		}
	}
	return false
}

func writeState(stateFile string, state State) error {
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	temporary := fmt.Sprintf("%s.tmp-%d-%d", stateFile, os.Getpid(), time.Now().UnixNano())
	if err := os.WriteFile(temporary, append(data, '\n'), 0o644); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, stateFile); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return nil
}

func WriteResolved(resolved assets.Resolved, outDir string) error {
	root, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	configData, err := jsonc.Stringify(resolved.Config)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, "opencode.json"), configData, 0o644); err != nil {
		return err
	}
	keys := make([]string, 0, len(resolved.Files))
	for key := range resolved.Files {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, relative := range keys {
		file := resolved.Files[relative]
		destination := filepath.Join(root, filepath.FromSlash(relative))
		relCheck, err := filepath.Rel(root, destination)
		if err != nil || strings.HasPrefix(relCheck, "..") || filepath.IsAbs(relCheck) {
			return fmt.Errorf("resolved file escapes output directory: %s", relative)
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(destination, file.Data, file.Mode); err != nil {
			return err
		}
		if err := os.Chmod(destination, file.Mode); err != nil {
			return err
		}
	}
	return nil
}

func swapOutputDir(staging, outputDir string) error {
	var oldDir string
	if info, err := lstat(outputDir); err != nil {
		return err
	} else if info != nil {
		oldDir = filepath.Join(filepath.Dir(outputDir), fmt.Sprintf(".old-%s-%d-%d", filepath.Base(outputDir), os.Getpid(), time.Now().UnixNano()))
		if err := os.Rename(outputDir, oldDir); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, outputDir); err != nil {
		if oldDir != "" {
			_ = os.Rename(oldDir, outputDir)
		}
		return err
	}
	if oldDir != "" {
		if err := os.RemoveAll(oldDir); err != nil {
			return err
		}
	}
	return nil
}

func lookPath(name string, env Env) (string, error) {
	pathValue := env["PATH"]
	if pathValue == "" {
		return "", exec.ErrNotFound
	}
	for _, dir := range filepath.SplitList(pathValue) {
		if dir == "" {
			dir = "."
		}
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", exec.ErrNotFound
}

func restartServiceBinary(binary string, env Env, messages *[]string) error {
	command := exec.Command(binary, "service", "restart")
	command.Env = env.List()
	output, err := command.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(output))
		if detail == "" {
			return fmt.Errorf("opencode service restart failed: %w", err)
		}
		return fmt.Errorf("opencode service restart failed: %s", detail)
	}
	*messages = append(*messages, "Restarted OpenCode's shared background service.")
	return nil
}

func runServiceRestart(env Env, messages *[]string) error {
	binary, err := lookPath("opencode", env)
	if errors.Is(err, exec.ErrNotFound) {
		*messages = append(*messages, "opencode was not found on PATH; restart OpenCode manually to load the updated configuration.")
		return nil
	}
	if err != nil {
		return err
	}
	return restartServiceBinary(binary, env, messages)
}

func serviceRunning(binary string, env Env) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "service", "status")
	command.Env = env.List()
	output, err := command.CombinedOutput()
	return err == nil && strings.TrimSpace(string(output)) != ""
}

func handleServiceRestart(env Env, explicit, noRestart, dryRun bool, messages *[]string) error {
	if noRestart {
		return nil
	}
	if explicit {
		if dryRun {
			*messages = append(*messages, "Would run: opencode service restart")
			return nil
		}
		return runServiceRestart(env, messages)
	}
	binary, err := lookPath("opencode", env)
	if errors.Is(err, exec.ErrNotFound) {
		if !dryRun {
			*messages = append(*messages, "opencode was not found on PATH; restart OpenCode manually to load the updated configuration.")
		}
		return nil
	}
	if err != nil {
		return err
	}
	running := serviceRunning(binary, env)
	if dryRun {
		if running {
			*messages = append(*messages, "Would run: opencode service restart")
		}
		return nil
	}
	if !running {
		*messages = append(*messages, "OpenCode background service is not running; restart OpenCode manually to load the updated configuration.")
		return nil
	}
	if err := restartServiceBinary(binary, env, messages); err != nil {
		*messages = append(*messages, fmt.Sprintf("Warning: could not restart OpenCode's background service: %v; restart OpenCode manually to load the updated configuration.", err))
		return nil
	}
	return nil
}

// RestartService explicitly restarts OpenCode's shared background service.
func RestartService(env Env) ([]string, error) {
	messages := []string{}
	if err := runServiceRestart(env, &messages); err != nil {
		return nil, err
	}
	return messages, nil
}

func validateInstalledLinks(paths Paths, entries []string, outputDir string) error {
	for _, entry := range entries {
		target := filepath.Join(paths.ConfigDir, entry)
		source := filepath.Join(outputDir, entry)
		info, err := lstat(target)
		if err != nil {
			return err
		}
		if info == nil || info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("validation failed: %s is not a symlink", target)
		}
		if actual, ok := readlink(target); !ok || actual != source {
			return fmt.Errorf("validation failed: %s does not point to %s", target, source)
		}
		if _, err := os.Stat(source); err != nil {
			return fmt.Errorf("validation failed: target missing for %s", target)
		}
	}
	configPath := filepath.Join(paths.ConfigDir, "opencode.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	if _, err := jsonc.Parse(data, "resolved config "+configPath); err != nil {
		return err
	}
	return nil
}

func buildPlan(paths Paths, resolved assets.Resolved, outputDir string, previous *State, force bool) (actions []planAction, conflicts []string, entries []string) {
	entries = assets.TopLevelEntries(resolved)
	previousLinks := map[string]StateLink{}
	if previous != nil {
		previousLinks = previous.Links
	}
	present := map[string]bool{}
	for _, entry := range entries {
		present[entry] = true
		source := filepath.Join(outputDir, entry)
		target := filepath.Join(paths.ConfigDir, entry)
		info, err := lstat(target)
		if err != nil {
			conflicts = append(conflicts, err.Error())
			continue
		}
		if info == nil {
			actions = append(actions, planAction{kind: actionLink, entry: entry, source: source, target: target})
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			current, _ := readlink(target)
			if current == source {
				actions = append(actions, planAction{kind: actionUnchanged, entry: entry, source: source, target: target})
			} else if previousLink, ok := previousLinks[entry]; ok && current == previousLink.Source {
				actions = append(actions, planAction{kind: actionReplaceOwned, entry: entry, source: source, target: target})
			} else if force {
				actions = append(actions, planAction{kind: actionBackupLink, entry: entry, source: source, target: target, backup: uniqueBackupPath(target)})
			} else {
				conflicts = append(conflicts, fmt.Sprintf("%s exists and is not the expected symlink", target))
			}
			continue
		}
		if force {
			actions = append(actions, planAction{kind: actionBackupLink, entry: entry, source: source, target: target, backup: uniqueBackupPath(target)})
		} else {
			conflicts = append(conflicts, fmt.Sprintf("%s exists and is not a symlink", target))
		}
	}

	previousKeys := make([]string, 0, len(previousLinks))
	for entry := range previousLinks {
		previousKeys = append(previousKeys, entry)
	}
	sort.Strings(previousKeys)
	for _, entry := range previousKeys {
		if present[entry] {
			continue
		}
		link := previousLinks[entry]
		info, err := lstat(link.Target)
		if err != nil {
			conflicts = append(conflicts, err.Error())
			continue
		}
		if info == nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if current, _ := readlink(link.Target); current == link.Source {
				actions = append(actions, planAction{kind: actionRemoveOwned, entry: entry, source: link.Source, target: link.Target})
				continue
			}
		}
		actions = append(actions, planAction{kind: actionSkipRemove, entry: entry, source: link.Source, target: link.Target, reason: "path is no longer an opencode-kit owned symlink"})
	}
	return actions, conflicts, entries
}

func describeFileDiff(file FileDiff) string {
	switch file.Change {
	case "added":
		return fmt.Sprintf("  + %s (%s)", file.Path, file.ModeTo)
	case "removed":
		return fmt.Sprintf("  - %s (%s)", file.Path, file.ModeFrom)
	case "mode-changed":
		return fmt.Sprintf("  ~ %s (mode %s -> %s)", file.Path, file.ModeFrom, file.ModeTo)
	default:
		if file.ModeFrom != "" || file.ModeTo != "" {
			return fmt.Sprintf("  ~ %s (changed, mode %s -> %s)", file.Path, file.ModeFrom, file.ModeTo)
		}
		return fmt.Sprintf("  ~ %s (changed)", file.Path)
	}
}

func describeAction(action planAction, dryRun bool) string {
	switch action.kind {
	case actionUnchanged:
		return ""
	case actionLink:
		if dryRun {
			return fmt.Sprintf("Would link %s -> %s", action.target, action.source)
		}
		return fmt.Sprintf("Linked %s -> %s", action.target, action.source)
	case actionReplaceOwned:
		if dryRun {
			return fmt.Sprintf("Would replace owned link %s -> %s", action.target, action.source)
		}
		return fmt.Sprintf("Replaced owned link %s -> %s", action.target, action.source)
	case actionBackupLink:
		if dryRun {
			return fmt.Sprintf("Would back up %s -> %s and link -> %s", action.target, action.backup, action.source)
		}
		return fmt.Sprintf("Backed up %s -> %s and linked -> %s", action.target, action.backup, action.source)
	case actionRemoveOwned:
		if dryRun {
			return fmt.Sprintf("Would remove %s", action.target)
		}
		return fmt.Sprintf("Removed %s", action.target)
	case actionSkipRemove:
		return fmt.Sprintf("Skipped removing %s (%s)", action.target, action.reason)
	}
	return ""
}

func Install(options InstallOptions) (InstallResult, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return InstallResult{}, err
	}
	userFS, userDir, err := resolveUserLayer(options.Assets, options.Env, options.UserDir)
	if err != nil {
		return InstallResult{}, err
	}
	moduleIDs := append([]string{}, options.Modules...)
	if len(moduleIDs) == 0 {
		if len(options.Names) == 0 {
			return InstallResult{}, fmt.Errorf("no modules or presets selected")
		}
		moduleIDs, err = assets.ResolveNames(userFS, options.Names)
		if err != nil {
			return InstallResult{}, err
		}
	}
	resolved, err := assets.ResolveModules(userFS, moduleIDs)
	if err != nil {
		return InstallResult{}, err
	}
	outputDir := paths.ManagedDir
	previous, err := readState(paths.StateFile)
	if err != nil {
		return InstallResult{}, err
	}
	actions, conflicts, entries := buildPlan(paths, resolved, outputDir, previous, options.Force)
	if len(conflicts) > 0 {
		var lines []string
		for _, conflict := range conflicts {
			lines = append(lines, "  - "+conflict)
		}
		return InstallResult{}, fmt.Errorf("installation blocked by existing paths:\n%s\nUse --force to back up and replace them.", strings.Join(lines, "\n"))
	}

	if options.DryRun {
		messages := []string{fmt.Sprintf("Resolved modules: %s", strings.Join(resolved.Modules, ", "))}
		hasChanges := false
		if previous == nil {
			messages = append(messages, fmt.Sprintf("Would create managed tree in %s (%d files).", outputDir, len(resolved.Files)+1))
			hasChanges = true
		} else if previous.OutputDir != outputDir {
			messages = append(messages, fmt.Sprintf("Would switch managed tree to %s.", outputDir))
			hasChanges = true
		} else if info, err := os.Stat(outputDir); err != nil || !info.IsDir() {
			messages = append(messages, fmt.Sprintf("Would create managed tree in %s (%d files).", outputDir, len(resolved.Files)+1))
			hasChanges = true
		} else if configChanged, configDiff, fileDiffs, err := compareManagedTree(resolved, outputDir); err != nil {
			messages = append(messages, fmt.Sprintf("Would update managed tree in %s.", outputDir))
			hasChanges = true
		} else {
			if configChanged {
				messages = append(messages, strings.TrimRight(configDiff, "\n"))
				hasChanges = true
			}
			for _, file := range fileDiffs {
				messages = append(messages, describeFileDiff(file))
				hasChanges = true
			}
		}
		for _, action := range actions {
			if message := describeAction(action, true); message != "" {
				messages = append(messages, message)
				hasChanges = true
			}
		}
		if !hasChanges {
			messages = append(messages, "Selected modules are already installed and up to date.")
		}
		if err := handleServiceRestart(options.Env, options.RestartService, options.NoRestartService, true, &messages); err != nil {
			return InstallResult{}, err
		}
		return InstallResult{Messages: messages, OutputDir: outputDir, ConfigDir: paths.ConfigDir}, nil
	}

	if err := os.MkdirAll(paths.DataDir, 0o755); err != nil {
		return InstallResult{}, err
	}
	staging, err := os.MkdirTemp(paths.DataDir, ".staging-")
	if err != nil {
		return InstallResult{}, err
	}
	staged := true
	defer func() {
		if staged {
			_ = os.RemoveAll(staging)
		}
	}()
	if err := WriteResolved(resolved, staging); err != nil {
		return InstallResult{}, err
	}
	if err := swapOutputDir(staging, outputDir); err != nil {
		return InstallResult{}, err
	}
	staged = false

	if err := os.MkdirAll(paths.ConfigDir, 0o755); err != nil {
		return InstallResult{}, err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var messages, warnings []string
	allUnchanged := true
	for _, action := range actions {
		if action.kind != actionUnchanged {
			allUnchanged = false
		}
		switch action.kind {
		case actionUnchanged:
			continue
		case actionBackupLink:
			if err := os.Rename(action.target, action.backup); err != nil {
				return InstallResult{}, err
			}
			if message := describeAction(action, false); message != "" {
				messages = append(messages, message)
			}
			if err := createSymlink(action.source, action.target); err != nil {
				return InstallResult{}, err
			}
		case actionReplaceOwned:
			if err := os.Remove(action.target); err != nil {
				return InstallResult{}, err
			}
			if err := createSymlink(action.source, action.target); err != nil {
				return InstallResult{}, err
			}
			if message := describeAction(action, false); message != "" {
				messages = append(messages, message)
			}
		case actionLink:
			if err := createSymlink(action.source, action.target); err != nil {
				return InstallResult{}, err
			}
			if message := describeAction(action, false); message != "" {
				messages = append(messages, message)
			}
		case actionRemoveOwned:
			if err := os.Remove(action.target); err != nil {
				return InstallResult{}, err
			}
			if message := describeAction(action, false); message != "" {
				messages = append(messages, message)
			}
		case actionSkipRemove:
			warnings = append(warnings, describeAction(action, false))
		}
	}
	if allUnchanged && len(warnings) == 0 {
		messages = append(messages, "Selected modules are already installed and up to date.")
	}
	messages = append(messages, warnings...)

	if err := validateInstalledLinks(paths, entries, outputDir); err != nil {
		return InstallResult{}, err
	}

	links := map[string]StateLink{}
	for _, entry := range entries {
		links[entry] = StateLink{
			Source:    filepath.Join(outputDir, entry),
			Target:    filepath.Join(paths.ConfigDir, entry),
			UpdatedAt: now,
		}
	}
	installedAt := now
	if previous != nil && previous.InstalledAt != "" {
		installedAt = previous.InstalledAt
	}
	state := State{
		Version:        2,
		Modules:        resolved.Modules,
		OutputDir:      outputDir,
		PackageVersion: options.Version,
		InstalledAt:    installedAt,
		UpdatedAt:      now,
		UserDir:        userDir,
		Links:          links,
	}
	if err := writeState(paths.StateFile, state); err != nil {
		return InstallResult{}, err
	}
	if err := handleServiceRestart(options.Env, options.RestartService, options.NoRestartService, false, &messages); err != nil {
		return InstallResult{}, err
	}
	messages = append(messages, fmt.Sprintf("Installed modules: %s.", strings.Join(resolved.Modules, ", ")))
	return InstallResult{Messages: messages, OutputDir: outputDir, ConfigDir: paths.ConfigDir}, nil
}

func Refresh(options RefreshOptions) (InstallResult, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return InstallResult{}, err
	}
	state, err := readState(paths.StateFile)
	if err != nil {
		return InstallResult{}, err
	}
	if state == nil {
		return InstallResult{}, fmt.Errorf("no opencode-kit installation found; run `opencode-kit install` first")
	}
	userDir := options.UserDir
	if userDir == "" {
		userDir = state.UserDir
	}
	return Install(InstallOptions{
		Modules:          state.Modules,
		DryRun:           options.DryRun,
		RestartService:   options.RestartService,
		NoRestartService: options.NoRestartService,
		ConfigDir:        paths.ConfigDir,
		Assets:           options.Assets,
		UserDir:          userDir,
		Env:              options.Env,
		Version:          options.Version,
	})
}

type LinkStatus struct {
	Entry  string `json:"entry"`
	Source string `json:"source"`
	Target string `json:"target"`
	Status string `json:"status"`
}

type StatusResult struct {
	Installed      bool         `json:"installed"`
	Modules        []string     `json:"modules,omitempty"`
	OutputDir      string       `json:"outputDir,omitempty"`
	PackageVersion string       `json:"packageVersion,omitempty"`
	UpdatedAt      string       `json:"updatedAt,omitempty"`
	UserDir        string       `json:"userDir,omitempty"`
	Overrides      []string     `json:"overrides,omitempty"`
	Presets        []string     `json:"presets,omitempty"`
	Entries        []LinkStatus `json:"entries"`
	Issues         []string     `json:"issues"`
}

func Status(env Env, configDir string) (StatusResult, error) {
	return statusWithAssets(env, configDir, nil)
}

// StatusWithAssets reports installation status plus user content overrides and
// presets whose expansion matches the installed module list.
func StatusWithAssets(env Env, configDir string, assetsFS fs.FS) (StatusResult, error) {
	return statusWithAssets(env, configDir, assetsFS)
}

func statusWithAssets(env Env, configDir string, assetsFS fs.FS) (StatusResult, error) {
	paths, err := ResolvePaths(env, configDir)
	if err != nil {
		return StatusResult{}, err
	}
	state, err := readState(paths.StateFile)
	if err != nil {
		return StatusResult{}, err
	}
	if state == nil {
		return StatusResult{Entries: []LinkStatus{}, Issues: []string{"opencode-kit is not installed"}}, nil
	}
	result := StatusResult{
		Installed:      true,
		Modules:        append([]string{}, state.Modules...),
		OutputDir:      state.OutputDir,
		PackageVersion: state.PackageVersion,
		UpdatedAt:      state.UpdatedAt,
		UserDir:        state.UserDir,
		Entries:        []LinkStatus{},
		Issues:         []string{},
	}
	if assetsFS != nil {
		statusUserContent(&result, state, paths, assetsFS, env)
	}
	if info, err := os.Stat(state.OutputDir); err != nil || !info.IsDir() {
		result.Issues = append(result.Issues, fmt.Sprintf("Managed output directory is missing: %s", state.OutputDir))
	}
	keys := make([]string, 0, len(state.Links))
	for entry := range state.Links {
		keys = append(keys, entry)
	}
	sort.Strings(keys)
	for _, entry := range keys {
		link := state.Links[entry]
		info, err := lstat(link.Target)
		if err != nil {
			return StatusResult{}, err
		}
		if info == nil {
			result.Entries = append(result.Entries, LinkStatus{Entry: entry, Source: link.Source, Target: link.Target, Status: "missing"})
			result.Issues = append(result.Issues, fmt.Sprintf("Missing link: %s", link.Target))
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			result.Entries = append(result.Entries, LinkStatus{Entry: entry, Source: link.Source, Target: link.Target, Status: "wrong-target"})
			result.Issues = append(result.Issues, fmt.Sprintf("Not a symlink: %s", link.Target))
			continue
		}
		actual, ok := readlink(link.Target)
		if !ok || actual != link.Source {
			result.Entries = append(result.Entries, LinkStatus{Entry: entry, Source: link.Source, Target: link.Target, Status: "wrong-target"})
			result.Issues = append(result.Issues, fmt.Sprintf("Symlink target changed: %s -> %s", link.Target, actual))
			continue
		}
		if _, err := os.Stat(link.Source); err != nil {
			result.Entries = append(result.Entries, LinkStatus{Entry: entry, Source: link.Source, Target: link.Target, Status: "missing-source"})
			result.Issues = append(result.Issues, fmt.Sprintf("Managed source missing: %s", link.Source))
			continue
		}
		result.Entries = append(result.Entries, LinkStatus{Entry: entry, Source: link.Source, Target: link.Target, Status: "ok"})
	}
	return result, nil
}

func statusUserContent(result *StatusResult, state *State, paths Paths, assetsFS fs.FS, env Env) {
	userDirOption := state.UserDir
	userFS, _, err := resolveUserLayer(assetsFS, env, userDirOption)
	if err != nil {
		result.Issues = append(result.Issues, fmt.Sprintf("User content error: %v", err))
	} else {
		presets, err := assets.ListPresets(userFS)
		if err == nil {
			for _, preset := range presets {
				moduleIDs, resolveErr := assets.ResolveNames(userFS, []string{preset.Name})
				if resolveErr == nil && reflect.DeepEqual(moduleIDs, state.Modules) {
					result.Presets = append(result.Presets, preset.Name)
				}
			}
		}
	}
	root := paths.UserDir
	if userDirOption != "" {
		if abs, absErr := filepath.Abs(userDirOption); absErr == nil {
			root = abs
		}
	}
	baseModules, moduleErr := assets.ListModules(assetsFS)
	basePresets, presetErr := assets.ListPresets(assetsFS)
	if moduleErr == nil {
		for _, module := range baseModules {
			if _, err := os.Stat(filepath.Join(root, "modules", module.Name)); err == nil {
				result.Overrides = append(result.Overrides, "module:"+module.Name)
			}
		}
	}
	if presetErr == nil {
		for _, preset := range basePresets {
			if _, err := os.Stat(filepath.Join(root, "presets", preset.Name+".json")); err == nil {
				result.Overrides = append(result.Overrides, "preset:"+preset.Name)
			}
		}
	}
}

func managedTreeMatches(resolved assets.Resolved, outputDir string) (bool, string, error) {
	expectedConfig, err := jsonc.Stringify(resolved.Config)
	if err != nil {
		return false, "", err
	}
	configPath := filepath.Join(outputDir, "opencode.json")
	actualConfig, err := os.ReadFile(configPath)
	if err != nil {
		return false, fmt.Sprintf("cannot read %s: %v", configPath, err), nil
	}
	if !bytes.Equal(actualConfig, expectedConfig) {
		expectedValue, err := jsonc.Parse(expectedConfig, "expected config")
		if err != nil {
			return false, "", err
		}
		actualValue, err := jsonc.Parse(actualConfig, configPath)
		if err != nil {
			return false, fmt.Sprintf("invalid managed opencode.json: %v", err), nil
		}
		if !reflect.DeepEqual(actualValue, expectedValue) {
			return false, "managed opencode.json differs from current modules output", nil
		}
	}

	expectedFiles := make(map[string]assets.ResolvedFile, len(resolved.Files))
	for relative, file := range resolved.Files {
		expectedFiles[filepath.FromSlash(relative)] = file
	}
	seen := make(map[string]bool, len(expectedFiles))
	var mismatch string
	err = filepath.WalkDir(outputDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == outputDir {
			return nil
		}
		relative, err := filepath.Rel(outputDir, path)
		if err != nil {
			return err
		}
		display := filepath.ToSlash(relative)
		if display == "opencode.json" {
			if entry.IsDir() {
				mismatch = "managed opencode.json is a directory"
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			mismatch = fmt.Sprintf("unexpected symlink in managed tree: %s", display)
			return nil
		}
		expected, ok := expectedFiles[relative]
		if !ok {
			mismatch = fmt.Sprintf("unexpected file in managed tree: %s", display)
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !modePermMatches(info.Mode(), expected.Mode) {
			mismatch = fmt.Sprintf("file mode differs from current modules output: %s", display)
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, expected.Data) {
			mismatch = fmt.Sprintf("file differs from current modules output: %s", display)
			return nil
		}
		seen[relative] = true
		return nil
	})
	if err != nil {
		return false, "", err
	}
	if mismatch != "" {
		return false, mismatch, nil
	}
	for relative := range expectedFiles {
		if !seen[relative] {
			return false, fmt.Sprintf("missing managed file: %s", filepath.ToSlash(relative)), nil
		}
	}
	return true, "", nil
}

type DoctorOptions struct {
	ConfigDir   string
	Env         Env
	Assets      fs.FS
	UserDir     string
	Schema      *schema.LoadedSchema
	SchemaLabel string
}

type DoctorCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

type DoctorResult struct {
	OK     bool          `json:"ok"`
	Checks []DoctorCheck `json:"checks"`
}

func doctorUserContent(options DoctorOptions, state *State, paths Paths, add func(string, bool, string)) fs.FS {
	if options.Assets == nil {
		return nil
	}
	userDirOption := options.UserDir
	if userDirOption == "" && state != nil {
		userDirOption = state.UserDir
	}
	assetFS, _, err := resolveUserLayer(options.Assets, options.Env, userDirOption)
	if err != nil {
		add("user directory", false, err.Error())
		return nil
	}
	modules, moduleErr := assets.ListModules(assetFS)
	var registryErrors []string
	if moduleErr != nil {
		registryErrors = append(registryErrors, moduleErr.Error())
	}
	presets, presetErr := assets.ListPresets(assetFS)
	if presetErr != nil {
		registryErrors = append(registryErrors, presetErr.Error())
	}
	if len(registryErrors) == 0 {
		moduleSet := make(map[string]bool, len(modules))
		for _, module := range modules {
			moduleSet[module.Name] = true
		}
		for _, preset := range presets {
			if moduleSet[preset.Name] {
				registryErrors = append(registryErrors, fmt.Sprintf("preset %q conflicts with module name", preset.Name))
			}
			for _, moduleID := range preset.Modules {
				if !moduleSet[moduleID] {
					registryErrors = append(registryErrors, fmt.Sprintf("preset %q references unknown module %q", preset.Name, moduleID))
				}
			}
		}
		if len(registryErrors) == 0 {
			add("content registry", true, fmt.Sprintf("%d module(s), %d preset(s)", len(modules), len(presets)))
		}
	}
	if len(registryErrors) > 0 {
		add("content registry", false, strings.Join(registryErrors, "; "))
	}

	root := paths.UserDir
	if userDirOption != "" {
		if abs, err := filepath.Abs(userDirOption); err == nil {
			root = abs
		}
	}
	baseModules, baseModulesErr := assets.ListModules(options.Assets)
	basePresets, basePresetsErr := assets.ListPresets(options.Assets)
	if baseModulesErr != nil || basePresetsErr != nil {
		return assetFS
	}
	var overrides []string
	for _, module := range baseModules {
		if _, err := os.Stat(filepath.Join(root, "modules", module.Name)); err == nil {
			overrides = append(overrides, "module:"+module.Name)
		}
	}
	for _, preset := range basePresets {
		if _, err := os.Stat(filepath.Join(root, "presets", preset.Name+".json")); err == nil {
			overrides = append(overrides, "preset:"+preset.Name)
		}
	}
	if len(overrides) > 0 {
		add("user overrides", true, strings.Join(overrides, ", "))
	} else {
		add("user overrides", true, "none")
	}
	return assetFS
}

func Doctor(options DoctorOptions) (DoctorResult, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return DoctorResult{}, err
	}
	var checks []DoctorCheck
	add := func(name string, ok bool, detail string) {
		checks = append(checks, DoctorCheck{Name: name, OK: ok, Detail: detail})
	}
	state, stateErr := readState(paths.StateFile)
	if stateErr != nil {
		add("state file", false, stateErr.Error())
	} else if state == nil {
		add("state file", false, "not installed")
	} else {
		add("state file", true, paths.StateFile)
	}
	userFS := doctorUserContent(options, state, paths, add)
	if stateErr != nil || state == nil {
		ok := true
		for _, check := range checks {
			if !check.OK {
				ok = false
			}
		}
		return DoctorResult{OK: ok, Checks: checks}, nil
	}

	if info, err := os.Stat(state.OutputDir); err != nil || !info.IsDir() {
		add("managed tree", false, state.OutputDir)
	} else {
		add("managed tree", true, state.OutputDir)
		if userFS != nil {
			resolved, resolveErr := assets.ResolveModules(userFS, state.Modules)
			if resolveErr != nil {
				add("modules", false, resolveErr.Error())
			} else {
				add("modules", true, strings.Join(state.Modules, ", "))
				match, detail, matchErr := managedTreeMatches(resolved, state.OutputDir)
				if matchErr != nil {
					add("managed content", false, matchErr.Error())
				} else if !match {
					add("managed content", false, detail)
				} else {
					add("managed content", true, state.OutputDir)
				}
			}
		}
	}

	keys := make([]string, 0, len(state.Links))
	for entry := range state.Links {
		keys = append(keys, entry)
	}
	sort.Strings(keys)
	for _, entry := range keys {
		link := state.Links[entry]
		info, err := lstat(link.Target)
		if err != nil {
			add("link "+entry, false, err.Error())
			continue
		}
		if info == nil {
			add("link "+entry, false, fmt.Sprintf("%s is missing", link.Target))
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			add("link "+entry, false, fmt.Sprintf("%s is not a symlink", link.Target))
			continue
		}
		actual, ok := readlink(link.Target)
		if !ok || actual != link.Source {
			add("link "+entry, false, fmt.Sprintf("%s points to %s", link.Target, actual))
			continue
		}
		if _, err := os.Stat(link.Source); err != nil {
			add("link "+entry, false, fmt.Sprintf("missing target %s", link.Source))
			continue
		}
		add("link "+entry, true, link.Target)
	}

	configPath := filepath.Join(state.OutputDir, "opencode.json")
	if link, ok := state.Links["opencode.json"]; ok {
		configPath = link.Source
	}
	var parsedConfig any
	if data, err := os.ReadFile(configPath); err != nil {
		add("config JSON", false, err.Error())
	} else if value, err := jsonc.Parse(data, configPath); err != nil {
		add("config JSON", false, err.Error())
	} else {
		parsedConfig = value
		add("config JSON", true, configPath)
	}

	if options.Schema != nil {
		label := "config schema"
		if options.SchemaLabel != "" {
			label = fmt.Sprintf("config schema (%s)", options.SchemaLabel)
		}
		if parsedConfig == nil {
			add(label, false, "skipped because config JSON could not be parsed")
		} else if valid, schemaErrors, err := schema.Validate(parsedConfig, options.Schema); err != nil {
			add(label, false, err.Error())
		} else if !valid {
			if len(schemaErrors) > 10 {
				schemaErrors = schemaErrors[:10]
			}
			add(label, false, strings.Join(schemaErrors, "; "))
		} else {
			add(label, true, "")
		}
	}

	ok := true
	for _, check := range checks {
		if !check.OK {
			ok = false
		}
	}
	return DoctorResult{OK: ok, Checks: checks}, nil
}

type UninstallOptions struct {
	DryRun    bool
	Purge     bool
	ConfigDir string
	Env       Env
}

func removeManagedData(paths Paths, dryRun bool) ([]string, error) {
	var messages []string
	managedInfo, err := lstat(paths.ManagedDir)
	if err != nil {
		return nil, err
	}
	if managedInfo != nil {
		if dryRun {
			messages = append(messages, fmt.Sprintf("Would remove managed module data: %s", paths.ManagedDir))
		} else {
			if err := os.RemoveAll(paths.ManagedDir); err != nil {
				return nil, err
			}
			messages = append(messages, fmt.Sprintf("Removed managed module data %s", paths.ManagedDir))
		}
	}
	entries, err := os.ReadDir(paths.DataDir)
	if errors.Is(err, os.ErrNotExist) {
		return messages, nil
	}
	if err != nil {
		return nil, err
	}
	remaining := len(entries)
	if dryRun && managedInfo != nil {
		for _, entry := range entries {
			if entry.Name() == filepath.Base(paths.ManagedDir) {
				remaining--
				break
			}
		}
	}
	if remaining == 0 {
		if dryRun {
			messages = append(messages, fmt.Sprintf("Would remove managed data directory: %s", paths.DataDir))
		} else {
			if err := os.Remove(paths.DataDir); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
			messages = append(messages, fmt.Sprintf("Removed managed data directory %s", paths.DataDir))
		}
	}
	return messages, nil
}

func Uninstall(options UninstallOptions) ([]string, int, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return nil, 0, err
	}
	state, err := readState(paths.StateFile)
	if err != nil {
		return nil, 0, err
	}
	if state == nil {
		messages := []string{"opencode-kit is not installed."}
		if options.Purge {
			purgeMessages, err := removeManagedData(paths, options.DryRun)
			if err != nil {
				return nil, 0, err
			}
			messages = append(messages, purgeMessages...)
		}
		return messages, 0, nil
	}
	var messages []string
	removed := 0
	keys := make([]string, 0, len(state.Links))
	for entry := range state.Links {
		keys = append(keys, entry)
	}
	sort.Strings(keys)
	for _, entry := range keys {
		link := state.Links[entry]
		info, err := lstat(link.Target)
		if err != nil {
			return nil, 0, err
		}
		if info == nil {
			messages = append(messages, fmt.Sprintf("Already missing: %s", link.Target))
			continue
		}
		actual, ok := readlink(link.Target)
		if info.Mode()&os.ModeSymlink == 0 || !ok || actual != link.Source {
			messages = append(messages, fmt.Sprintf("Skipped %s (%s): no longer an opencode-kit symlink", link.Target, entry))
			continue
		}
		if options.DryRun {
			messages = append(messages, fmt.Sprintf("Would remove %s", link.Target))
		} else {
			if err := os.Remove(link.Target); err != nil {
				return nil, 0, err
			}
			messages = append(messages, fmt.Sprintf("Removed %s", link.Target))
		}
		removed++
	}
	if options.DryRun {
		if options.Purge {
			messages = append(messages, "Would remove state file.")
		} else {
			messages = append(messages, "Would remove state file and leave managed module data in place.")
		}
	} else {
		if err := os.Remove(paths.StateFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, 0, err
		}
		messages = append(messages, fmt.Sprintf("Removed state file %s", paths.StateFile))
	}
	if options.Purge {
		purgeMessages, err := removeManagedData(paths, options.DryRun)
		if err != nil {
			return nil, 0, err
		}
		messages = append(messages, purgeMessages...)
	}
	return messages, removed, nil
}
