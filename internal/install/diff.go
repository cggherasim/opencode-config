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
	Names     []string
	ConfigDir string
	Env       Env
	Assets    fs.FS
	UserDir   string
}

type FileDiff struct {
	Path     string `json:"path"`
	Change   string `json:"change"`
	ModeFrom string `json:"modeFrom,omitempty"`
	ModeTo   string `json:"modeTo,omitempty"`
}

type DiffResult struct {
	Modules        []string   `json:"modules"`
	CurrentModules []string   `json:"currentModules,omitempty"`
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

// Diff compares the current managed tree against a target module selection.
// With no names, the active module list and recorded user directory are used.
func Diff(options DiffOptions) (DiffResult, error) {
	paths, err := ResolvePaths(options.Env, options.ConfigDir)
	if err != nil {
		return DiffResult{}, err
	}
	state, err := readState(paths.StateFile)
	if err != nil {
		return DiffResult{}, err
	}
	if state == nil {
		return DiffResult{}, fmt.Errorf("no opencode-kit installation found; run `opencode-kit install` first")
	}

	userDir := options.UserDir
	if userDir == "" && len(options.Names) == 0 {
		userDir = state.UserDir
	}
	assetFS, _, err := resolveUserLayer(options.Assets, options.Env, userDir)
	if err != nil {
		return DiffResult{}, err
	}
	targetModules := append([]string{}, state.Modules...)
	if len(options.Names) > 0 {
		targetModules, err = assets.ResolveNames(assetFS, options.Names)
		if err != nil {
			return DiffResult{}, err
		}
	}
	resolved, err := assets.ResolveModules(assetFS, targetModules)
	if err != nil {
		return DiffResult{}, err
	}

	if info, err := os.Stat(state.OutputDir); err != nil || !info.IsDir() {
		return DiffResult{}, fmt.Errorf("managed output directory is missing: %s", state.OutputDir)
	}

	configChanged, configDiff, files, err := compareManagedTree(resolved, state.OutputDir)
	if err != nil {
		return DiffResult{}, err
	}
	result := DiffResult{
		Modules:        append([]string{}, resolved.Modules...),
		CurrentModules: append([]string{}, state.Modules...),
		HasDifferences: configChanged || len(files) > 0,
		ConfigChanged:  configChanged,
		ConfigDiff:     configDiff,
		Files:          files,
	}
	return result, nil
}

func compareManagedTree(resolved assets.Resolved, outputDir string) (bool, string, []FileDiff, error) {
	files := []FileDiff{}
	currentConfigData, err := os.ReadFile(filepath.Join(outputDir, "opencode.json"))
	if err != nil {
		return false, "", nil, err
	}
	currentConfigValue, err := jsonc.Parse(currentConfigData, filepath.Join(outputDir, "opencode.json"))
	if err != nil {
		return false, "", nil, err
	}
	targetConfigData, err := jsonc.Stringify(resolved.Config)
	if err != nil {
		return false, "", nil, err
	}
	configChanged := false
	configDiff := ""
	if !reflect.DeepEqual(currentConfigValue, resolved.Config) {
		currentObject, ok := currentConfigValue.(map[string]any)
		if !ok {
			return false, "", nil, fmt.Errorf("managed opencode.json is not a JSON object")
		}
		canonicalCurrent, err := jsonc.Stringify(currentObject)
		if err != nil {
			return false, "", nil, err
		}
		configChanged = true
		configDiff = unifiedDiff(string(canonicalCurrent), string(targetConfigData), "current/opencode.json", "target/opencode.json")
	}

	currentFiles := map[string]managedFile{}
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
		return false, "", nil, err
	}

	targetFiles := resolved.Files
	for relative, targetFile := range targetFiles {
		currentFile, exists := currentFiles[relative]
		if !exists {
			files = append(files, FileDiff{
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
			files = append(files, diff)
			continue
		}
		if currentFile.mode != targetFile.Mode.Perm() {
			files = append(files, FileDiff{
				Path:     relative,
				Change:   "mode-changed",
				ModeFrom: formatMode(currentFile.mode),
				ModeTo:   formatMode(targetFile.Mode),
			})
		}
	}
	for relative, currentFile := range currentFiles {
		if _, exists := targetFiles[relative]; !exists {
			files = append(files, FileDiff{
				Path:     relative,
				Change:   "removed",
				ModeFrom: formatMode(currentFile.mode),
			})
		}
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})
	return configChanged, configDiff, files, nil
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
