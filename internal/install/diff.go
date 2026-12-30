package install

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/assets"
	"github.com/cggherasim/opencode-kit/internal/jsonc"
)

type DiffOptions struct {
	Profile   string
	ConfigDir string
	Env       Env
	Assets    fs.FS
	AssetsDir string
	Overlays  []string
}

type FileDiff struct {
	Path     string `json:"path"`
	Change   string `json:"change"`
	ModeFrom string `json:"modeFrom,omitempty"`
	ModeTo   string `json:"modeTo,omitempty"`
}

type DiffResult struct {
	Profile        string     `json:"profile"`
	CurrentProfile string     `json:"currentProfile,omitempty"`
	HasDifferences bool       `json:"hasDifferences"`
	ConfigChanged  bool       `json:"configChanged"`
	ConfigDiff     string     `json:"configDiff,omitempty"`
	Files          []FileDiff `json:"files"`
}

type managedFile struct {
	data []byte
	mode fs.FileMode
}

func formatMode(mode fs.FileMode) string {
	return fmt.Sprintf("%04o", mode.Perm())
}

// DiffProfile compares the current managed tree against a target profile
// resolution. With no profile option, the active profile and recorded overlays
// are compared against the managed tree.
func DiffProfile(options DiffOptions) (DiffResult, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return DiffResult{}, err
	}
	state, err := readState(paths.StateFile)
	if err != nil {
		return DiffResult{}, err
	}
	if state == nil {
		return DiffResult{}, fmt.Errorf("no opencode-kit installation found; run `opencode-kit install <profile>` first")
	}

	targetProfile := options.Profile
	if targetProfile == "" {
		targetProfile = state.Profile
	}
	assetsDir := options.AssetsDir
	if assetsDir == "" && options.Profile == "" {
		assetsDir = state.AssetsDir
	}
	assetFS, _, err := resolveAssetLayer(options.Assets, options.Env, assetsDir)
	if err != nil {
		return DiffResult{}, err
	}
	resolved, err := assets.ResolveProfile(assetFS, targetProfile)
	if err != nil {
		return DiffResult{}, err
	}
	overlays := options.Overlays
	if len(overlays) == 0 && options.Profile == "" {
		overlays = state.Overlays
	}
	normalizedOverlays, err := ResolveOverlayPaths(overlays)
	if err != nil {
		return DiffResult{}, err
	}
	resolved, err = assets.ApplyConfigOverlays(resolved, normalizedOverlays)
	if err != nil {
		return DiffResult{}, err
	}

	if info, err := os.Stat(state.OutputDir); err != nil || !info.IsDir() {
		return DiffResult{}, fmt.Errorf("managed output directory is missing: %s", state.OutputDir)
	}

	result := DiffResult{
		Profile:        resolved.Profile,
		CurrentProfile: state.Profile,
		Files:          []FileDiff{},
	}

	currentConfigData, err := os.ReadFile(filepath.Join(state.OutputDir, "opencode.json"))
	if err != nil {
		return DiffResult{}, err
	}
	currentConfigValue, err := jsonc.Parse(currentConfigData, filepath.Join(state.OutputDir, "opencode.json"))
	if err != nil {
		return DiffResult{}, err
	}
	targetConfigData, err := jsonc.Stringify(resolved.Config)
	if err != nil {
		return DiffResult{}, err
	}
	if !reflect.DeepEqual(currentConfigValue, resolved.Config) {
		currentObject, ok := currentConfigValue.(map[string]any)
		if !ok {
			return DiffResult{}, fmt.Errorf("managed opencode.json is not a JSON object")
		}
		canonicalCurrent, err := jsonc.Stringify(currentObject)
		if err != nil {
			return DiffResult{}, err
		}
		result.ConfigChanged = true
		result.ConfigDiff = unifiedDiff(string(canonicalCurrent), string(targetConfigData), "current/opencode.json", "target/opencode.json")
	}

	currentFiles := map[string]managedFile{}
	err = filepath.WalkDir(state.OutputDir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == state.OutputDir {
			return nil
		}
		relative, err := filepath.Rel(state.OutputDir, path)
		if err != nil {
			return err
		}
		display := filepath.ToSlash(relative)
		if display == "opencode.json" {
			if entry.IsDir() {
				return fmt.Errorf("managed opencode.json is a directory")
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symlink in managed tree: %s", display)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported file type in managed tree: %s", display)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		currentFiles[display] = managedFile{data: data, mode: info.Mode().Perm()}
		return nil
	})
	if err != nil {
		return DiffResult{}, err
	}

	targetFiles := make(map[string]assets.ResolvedFile, len(resolved.Files))
	for relative, file := range resolved.Files {
		targetFiles[relative] = file
	}
	for relative, targetFile := range targetFiles {
		currentFile, exists := currentFiles[relative]
		if !exists {
			result.Files = append(result.Files, FileDiff{
				Path:   relative,
				Change: "added",
				ModeTo: formatMode(targetFile.Mode),
			})
			continue
		}
		if !bytes.Equal(currentFile.data, targetFile.Data) {
			diff := FileDiff{Path: relative, Change: "changed"}
			if currentFile.mode != targetFile.Mode.Perm() {
				diff.ModeFrom = formatMode(currentFile.mode)
				diff.ModeTo = formatMode(targetFile.Mode)
			}
			result.Files = append(result.Files, diff)
			continue
		}
		if currentFile.mode != targetFile.Mode.Perm() {
			result.Files = append(result.Files, FileDiff{
				Path:     relative,
				Change:   "mode-changed",
				ModeFrom: formatMode(currentFile.mode),
				ModeTo:   formatMode(targetFile.Mode),
			})
		}
	}
	for relative, currentFile := range currentFiles {
		if _, exists := targetFiles[relative]; !exists {
			result.Files = append(result.Files, FileDiff{
				Path:     relative,
				Change:   "removed",
				ModeFrom: formatMode(currentFile.mode),
			})
		}
	}
	sort.Slice(result.Files, func(i, j int) bool {
		return result.Files[i].Path < result.Files[j].Path
	})
	result.HasDifferences = result.ConfigChanged || len(result.Files) > 0
	return result, nil
}

type diffOp struct {
	kind byte
	text string
}

func splitDiffLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func unifiedDiff(oldText, newText, oldLabel, newLabel string) string {
	oldLines := splitDiffLines(oldText)
	newLines := splitDiffLines(newText)
	oldLen, newLen := len(oldLines), len(newLines)
	lcs := make([][]int, oldLen+1)
	for i := range lcs {
		lcs[i] = make([]int, newLen+1)
	}
	for i := oldLen - 1; i >= 0; i-- {
		for j := newLen - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < oldLen || j < newLen {
		if i < oldLen && j < newLen && oldLines[i] == newLines[j] {
			ops = append(ops, diffOp{kind: ' ', text: oldLines[i]})
			i++
			j++
		} else if j < newLen && (i == oldLen || lcs[i][j+1] > lcs[i+1][j]) {
			ops = append(ops, diffOp{kind: '+', text: newLines[j]})
			j++
		} else {
			ops = append(ops, diffOp{kind: '-', text: oldLines[i]})
			i++
		}
	}

	const context = 3
	type lineRange struct{ start, end int }
	var ranges []lineRange
	for index, op := range ops {
		if op.kind == ' ' {
			continue
		}
		start := index - context
		if start < 0 {
			start = 0
		}
		end := index + context + 1
		if end > len(ops) {
			end = len(ops)
		}
		if len(ranges) > 0 && start <= ranges[len(ranges)-1].end {
			if end > ranges[len(ranges)-1].end {
				ranges[len(ranges)-1].end = end
			}
		} else {
			ranges = append(ranges, lineRange{start: start, end: end})
		}
	}
	if len(ranges) == 0 {
		return ""
	}
	oldBefore := make([]int, len(ops)+1)
	newBefore := make([]int, len(ops)+1)
	for index, op := range ops {
		oldBefore[index+1] = oldBefore[index]
		newBefore[index+1] = newBefore[index]
		if op.kind != '+' {
			oldBefore[index+1]++
		}
		if op.kind != '-' {
			newBefore[index+1]++
		}
	}

	var builder strings.Builder
	fmt.Fprintf(&builder, "--- %s\n+++ %s\n", oldLabel, newLabel)
	for _, rng := range ranges {
		oldCount := oldBefore[rng.end] - oldBefore[rng.start]
		newCount := newBefore[rng.end] - newBefore[rng.start]
		oldStart := oldBefore[rng.start] + 1
		newStart := newBefore[rng.start] + 1
		if oldCount == 0 {
			oldStart = oldBefore[rng.start]
		}
		if newCount == 0 {
			newStart = newBefore[rng.start]
		}
		fmt.Fprintf(&builder, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for _, op := range ops[rng.start:rng.end] {
			builder.WriteByte(op.kind)
			builder.WriteString(op.text)
			if !strings.HasSuffix(op.text, "\n") {
				builder.WriteByte('\n')
			}
		}
	}
	return builder.String()
}
