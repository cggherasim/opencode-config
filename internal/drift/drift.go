package drift

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ManifestSkill struct {
	Source        string            `json:"source,omitempty"`
	SourceURL     string            `json:"sourceUrl,omitempty"`
	UpstreamPath  string            `json:"upstreamPath,omitempty"`
	LocalChanges  string            `json:"localChanges,omitempty"`
	SnapshotFiles map[string]string `json:"snapshotFiles,omitempty"`
}

type Manifest struct {
	Version    int                      `json:"version"`
	CapturedAt string                   `json:"capturedAt,omitempty"`
	Skills     map[string]ManifestSkill `json:"skills"`
}

type SkillDrift struct {
	Name    string
	Missing []string
	Added   []string
	Changed []string
}

type Result struct {
	Drift    []SkillDrift
	Messages []string
	Recorded []string
	OK       bool
}

func ignored(name string) bool {
	return name == "__pycache__" || name == ".DS_Store" || strings.HasSuffix(name, ".pyc") || strings.HasSuffix(name, ".pyo")
}

func hashFiles(dir string) (map[string]string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir {
			return nil
		}
		if ignored(entry.Name()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(data)
		hashes[filepath.ToSlash(relative)] = hex.EncodeToString(digest[:])
		return nil
	})
	return hashes, err
}

func compare(expected map[string]string, actual map[string]string) (missing, added, changed []string) {
	for key := range expected {
		actualValue, ok := actual[key]
		if !ok {
			missing = append(missing, key)
		} else if actualValue != expected[key] {
			changed = append(changed, key)
		}
	}
	for key := range actual {
		if _, ok := expected[key]; !ok {
			added = append(added, key)
		}
	}
	sort.Strings(missing)
	sort.Strings(added)
	sort.Strings(changed)
	return
}

func Check(assetsDir, upstreamDir string, record, quiet bool) (Result, error) {
	manifestPath := filepath.Join(assetsDir, "components", "skills-overrides", "manifest.json")
	overridesDir := filepath.Join(assetsDir, "components", "skills-overrides", "files", "skills")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{}, fmt.Errorf("skill drift manifest not found: %s", manifestPath)
		}
		return Result{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Result{}, fmt.Errorf("invalid drift manifest %s: %w", manifestPath, err)
	}
	if manifest.Skills == nil {
		return Result{}, fmt.Errorf("invalid drift manifest %s: missing skills map", manifestPath)
	}

	var overrideNames []string
	entries, err := os.ReadDir(overridesDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
				overrideNames = append(overrideNames, entry.Name())
			}
		}
	}
	sort.Strings(overrideNames)
	manifestNames := make([]string, 0, len(manifest.Skills))
	for name := range manifest.Skills {
		manifestNames = append(manifestNames, name)
	}
	sort.Strings(manifestNames)

	overrideSet := map[string]bool{}
	for _, name := range overrideNames {
		overrideSet[name] = true
	}
	manifestSet := map[string]bool{}
	for _, name := range manifestNames {
		manifestSet[name] = true
	}
	var missingEntries, missingOverrides []string
	for _, name := range overrideNames {
		if !manifestSet[name] {
			missingEntries = append(missingEntries, name)
		}
	}
	for _, name := range manifestNames {
		if !overrideSet[name] {
			missingOverrides = append(missingOverrides, name)
		}
	}
	if len(missingEntries) > 0 || len(missingOverrides) > 0 {
		var parts []string
		if len(missingEntries) > 0 {
			parts = append(parts, "override directories missing from manifest: "+strings.Join(missingEntries, ", "))
		}
		if len(missingOverrides) > 0 {
			parts = append(parts, "manifest entries missing override directories: "+strings.Join(missingOverrides, ", "))
		}
		return Result{}, fmt.Errorf("%s", strings.Join(parts, "; "))
	}

	hashesByName := map[string]map[string]string{}
	for _, name := range manifestNames {
		upstream := filepath.Join(upstreamDir, name)
		info, statErr := os.Stat(upstream)
		if statErr != nil || !info.IsDir() {
			return Result{}, fmt.Errorf("upstream skill directory not found: %s", upstream)
		}
		hashes, err := hashFiles(upstream)
		if err != nil {
			return Result{}, err
		}
		hashesByName[name] = hashes
	}

	if record {
		var messages, recorded []string
		for _, name := range manifestNames {
			hashes := hashesByName[name]
			skill := manifest.Skills[name]
			snapshot := make(map[string]string, len(hashes))
			for key, value := range hashes {
				snapshot[key] = value
			}
			skill.SnapshotFiles = snapshot
			manifest.Skills[name] = skill
			messages = append(messages, fmt.Sprintf("Recorded %s (%d files)", name, len(hashes)))
			recorded = append(recorded, name)
		}
		encoded, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return Result{}, err
		}
		if err := os.WriteFile(manifestPath, append(encoded, '\n'), 0o644); err != nil {
			return Result{}, err
		}
		return Result{Messages: messages, Recorded: recorded, OK: true}, nil
	}

	var drift []SkillDrift
	for _, name := range manifestNames {
		expected := manifest.Skills[name].SnapshotFiles
		if expected == nil {
			expected = map[string]string{}
		}
		missing, added, changed := compare(expected, hashesByName[name])
		if len(missing) > 0 || len(added) > 0 || len(changed) > 0 {
			drift = append(drift, SkillDrift{Name: name, Missing: missing, Added: added, Changed: changed})
		}
	}
	if len(drift) > 0 {
		return Result{
			Drift: drift,
			Messages: []string{
				fmt.Sprintf("%d skill(s) differ from the recorded upstream snapshot. Review and refresh the override, then run with --record.", len(drift)),
			},
			OK: false,
		}, nil
	}
	var messages []string
	if !quiet {
		messages = append(messages, fmt.Sprintf("No skill drift detected across %d overrides.", len(manifestNames)))
	}
	return Result{Messages: messages, OK: true}, nil
}
