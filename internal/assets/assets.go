package assets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/cggherasim/opencode-kit/internal/jsonc"
)

var ManagedEntries = []string{
	"opencode.json",
	"AGENTS.md",
	"agents",
	"skills",
	"commands",
	"themes",
	"plugins",
	"cli.json",
}

var managedEntrySet = func() map[string]bool {
	set := make(map[string]bool, len(ManagedEntries))
	for _, entry := range ManagedEntries {
		set[entry] = true
	}
	return set
}()

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

type ModuleManifest struct {
	Name        string
	Description string
}

type PresetManifest struct {
	Name        string
	Description string
	Modules     []string
	Order       int
}

type ModuleSummary struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type PresetSummary struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Modules     []string `json:"modules"`
	Order       int      `json:"order,omitempty"`
}

type ResolvedFile struct {
	Data []byte
	Mode fs.FileMode
}

type Resolved struct {
	Modules []string
	Config  map[string]any
	Files   map[string]ResolvedFile
}

func listDirectories(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func validateID(id, kind string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid %s id %q: use lowercase letters, digits, and hyphens", kind, id)
	}
	return nil
}

// ValidateID validates a module, preset, or other content identifier.
func ValidateID(id, kind string) error {
	return validateID(id, kind)
}

func validateKnownKeys(raw map[string]any, allowed []string, label string) error {
	allowedSet := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		allowedSet[key] = true
	}
	var unknown []string
	for key := range raw {
		if !allowedSet[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("unknown key(s) in %s: %s", label, strings.Join(unknown, ", "))
	}
	return nil
}

func optionalString(raw map[string]any, key string) (string, bool, error) {
	value, exists := raw[key]
	if !exists {
		return "", false, nil
	}
	text, ok := value.(string)
	if !ok {
		return "", false, fmt.Errorf("%s must be a string", key)
	}
	return text, true, nil
}

func optionalInt(raw map[string]any, key string) (int, bool, error) {
	value, exists := raw[key]
	if !exists {
		return 0, false, nil
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, false, fmt.Errorf("%s must be an integer", key)
	}
	parsed, err := strconv.Atoi(number.String())
	if err != nil || parsed < 0 {
		return 0, false, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return parsed, true, nil
}

func LoadModuleManifest(fsys fs.FS, moduleID string) (ModuleManifest, error) {
	if err := validateID(moduleID, "module"); err != nil {
		return ModuleManifest{}, err
	}
	dir := path.Join("modules", moduleID)
	info, err := fs.Stat(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) || err != nil || !info.IsDir() {
		return ModuleManifest{}, fmt.Errorf("module not found: %s", moduleID)
	}
	filePath := path.Join(dir, "module.json")
	data, err := fs.ReadFile(fsys, filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return ModuleManifest{}, fmt.Errorf("missing module.json in %s", dir)
	}
	if err != nil {
		return ModuleManifest{}, err
	}
	raw, err := jsonc.ParseObject(data, filePath)
	if err != nil {
		return ModuleManifest{}, err
	}
	if err := validateKnownKeys(raw, []string{"name", "description"}, fmt.Sprintf("module %q", moduleID)); err != nil {
		return ModuleManifest{}, err
	}
	manifest := ModuleManifest{Name: moduleID}
	if name, exists, err := optionalString(raw, "name"); err != nil {
		return ModuleManifest{}, fmt.Errorf("module %q name must be a string", moduleID)
	} else if exists {
		if name != moduleID {
			return ModuleManifest{}, fmt.Errorf("module %q name must match its directory", moduleID)
		}
		manifest.Name = name
	}
	if description, exists, err := optionalString(raw, "description"); err != nil {
		return ModuleManifest{}, fmt.Errorf("module %q description must be a string", moduleID)
	} else if exists {
		manifest.Description = description
	}
	return manifest, nil
}

func ListModules(fsys fs.FS) ([]ModuleSummary, error) {
	names, err := listDirectories(fsys, "modules")
	if err != nil {
		return nil, err
	}
	summaries := make([]ModuleSummary, 0, len(names))
	for _, name := range names {
		manifest, err := LoadModuleManifest(fsys, name)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, ModuleSummary{
			Name:        name,
			Description: manifest.Description,
		})
	}
	return summaries, nil
}

func LoadPresetManifest(fsys fs.FS, presetID string) (PresetManifest, error) {
	if err := validateID(presetID, "preset"); err != nil {
		return PresetManifest{}, err
	}
	filePath := path.Join("presets", presetID+".json")
	data, err := fs.ReadFile(fsys, filePath)
	if errors.Is(err, fs.ErrNotExist) {
		return PresetManifest{}, fmt.Errorf("preset not found: %s", presetID)
	}
	if err != nil {
		return PresetManifest{}, err
	}
	raw, err := jsonc.ParseObject(data, filePath)
	if err != nil {
		return PresetManifest{}, err
	}
	if err := validateKnownKeys(raw, []string{"name", "description", "modules", "order"}, fmt.Sprintf("preset %q", presetID)); err != nil {
		return PresetManifest{}, err
	}
	manifest := PresetManifest{Name: presetID}
	if name, exists, err := optionalString(raw, "name"); err != nil {
		return PresetManifest{}, fmt.Errorf("preset %q name must be a string", presetID)
	} else if exists {
		if name != presetID {
			return PresetManifest{}, fmt.Errorf("preset %q name must match its file name", presetID)
		}
		manifest.Name = name
	}
	if description, exists, err := optionalString(raw, "description"); err != nil {
		return PresetManifest{}, fmt.Errorf("preset %q description must be a string", presetID)
	} else if exists {
		manifest.Description = description
	}
	if order, exists, err := optionalInt(raw, "order"); err != nil {
		return PresetManifest{}, fmt.Errorf("preset %q: %w", presetID, err)
	} else if exists {
		manifest.Order = order
	}
	modulesRaw, exists := raw["modules"]
	if !exists {
		return PresetManifest{}, fmt.Errorf("preset %q must list modules", presetID)
	}
	list, ok := modulesRaw.([]any)
	if !ok {
		return PresetManifest{}, fmt.Errorf("preset %q modules must be an array of strings", presetID)
	}
	if len(list) == 0 {
		return PresetManifest{}, fmt.Errorf("preset %q must list at least one module", presetID)
	}
	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			return PresetManifest{}, fmt.Errorf("preset %q modules must be an array of strings", presetID)
		}
		if err := validateID(text, "module"); err != nil {
			return PresetManifest{}, fmt.Errorf("preset %q: %w", presetID, err)
		}
		manifest.Modules = append(manifest.Modules, text)
	}
	return manifest, nil
}

func ListPresets(fsys fs.FS) ([]PresetSummary, error) {
	entries, err := fs.ReadDir(fsys, "presets")
	if errors.Is(err, fs.ErrNotExist) {
		return []PresetSummary{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(entry.Name(), ".json"))
	}
	sort.Strings(ids)
	summaries := make([]PresetSummary, 0, len(ids))
	for _, id := range ids {
		manifest, err := LoadPresetManifest(fsys, id)
		if err != nil {
			return nil, err
		}
		modules := append([]string{}, manifest.Modules...)
		summaries = append(summaries, PresetSummary{
			Name:        manifest.Name,
			Description: manifest.Description,
			Modules:     modules,
			Order:       manifest.Order,
		})
	}
	sort.SliceStable(summaries, func(i, j int) bool {
		left, right := summaries[i].Order, summaries[j].Order
		if left == 0 {
			left = 1000
		}
		if right == 0 {
			right = 1000
		}
		if left != right {
			return left < right
		}
		return summaries[i].Name < summaries[j].Name
	})
	return summaries, nil
}

// ResolveNames expands preset names and module names into a deduplicated,
// ordered module list.
func ResolveNames(fsys fs.FS, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, fmt.Errorf("no modules or presets selected")
	}
	modules, err := ListModules(fsys)
	if err != nil {
		return nil, err
	}
	presets, err := ListPresets(fsys)
	if err != nil {
		return nil, err
	}
	moduleSet := make(map[string]bool, len(modules))
	for _, module := range modules {
		moduleSet[module.Name] = true
	}
	presetModules := make(map[string][]string, len(presets))
	for _, preset := range presets {
		presetModules[preset.Name] = preset.Modules
	}
	var result []string
	seen := map[string]bool{}
	for _, rawName := range names {
		name := strings.TrimSpace(rawName)
		if name == "" {
			return nil, fmt.Errorf("empty module or preset name")
		}
		_, isModule := moduleSet[name]
		preset, isPreset := presetModules[name]
		if isModule && isPreset {
			return nil, fmt.Errorf("name %q matches both a module and a preset", name)
		}
		if isPreset {
			for _, moduleID := range preset {
				if !seen[moduleID] {
					seen[moduleID] = true
					result = append(result, moduleID)
				}
			}
			continue
		}
		if isModule {
			if !seen[name] {
				seen[name] = true
				result = append(result, name)
			}
			continue
		}
		return nil, fmt.Errorf("unknown module or preset: %s", name)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("selection contains no modules")
	}
	return result, nil
}

func readOptionalConfigFragment(fsys fs.FS, dir, label string) (map[string]any, error) {
	jsonPath := path.Join(dir, "config.json")
	jsoncPath := path.Join(dir, "config.jsonc")
	_, jsonErr := fs.Stat(fsys, jsonPath)
	_, jsoncErr := fs.Stat(fsys, jsoncPath)
	hasJSON := jsonErr == nil
	hasJSONC := jsoncErr == nil
	if hasJSON && hasJSONC {
		return nil, fmt.Errorf("both config.json and config.jsonc exist in %s", dir)
	}
	if !hasJSON && !hasJSONC {
		return nil, nil
	}
	filePath := jsonPath
	if hasJSONC {
		filePath = jsoncPath
	}
	data, err := fs.ReadFile(fsys, filePath)
	if err != nil {
		return nil, err
	}
	return jsonc.ParseObject(data, label)
}

func collectFiles(fsys fs.FS, sourceDir, origin string, files map[string]ResolvedFile) error {
	info, err := fs.Stat(fsys, sourceDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s files path is not a directory: %s", origin, sourceDir)
	}
	err = fs.WalkDir(fsys, sourceDir, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if current == sourceDir {
			return nil
		}
		relative := strings.TrimPrefix(current, sourceDir+"/")
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not supported in %s files: %s", origin, relative)
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unsupported file type in %s files: %s", origin, relative)
		}
		data, err := fs.ReadFile(fsys, current)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if bytes.HasPrefix(data, []byte("#!")) {
			mode = 0o755
		}
		files[relative] = ResolvedFile{Data: data, Mode: mode}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func validateFileMap(files map[string]ResolvedFile) error {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, relative := range keys {
		if relative == "" || strings.HasPrefix(relative, "/") || strings.Contains(relative, "\\") {
			return fmt.Errorf("invalid file path in resolved modules: %s", relative)
		}
		segments := strings.Split(relative, "/")
		for _, segment := range segments {
			if segment == "" || segment == "." || segment == ".." {
				return fmt.Errorf("invalid file path in resolved modules: %s", relative)
			}
		}
		if relative == "opencode.json" {
			return fmt.Errorf("module files may not provide opencode.json; use a config fragment instead")
		}
		if !managedEntrySet[segments[0]] {
			return fmt.Errorf("unsupported top-level entry %q in resolved files (path: %s)", segments[0], relative)
		}
	}
	pathSet := make(map[string]bool, len(keys))
	for _, key := range keys {
		pathSet[key] = true
	}
	for _, relative := range keys {
		segments := strings.Split(relative, "/")
		for i := 1; i < len(segments); i++ {
			prefix := strings.Join(segments[:i], "/")
			if pathSet[prefix] {
				return fmt.Errorf("file/directory conflict in resolved modules: %q and %q", prefix, relative)
			}
		}
	}
	return nil
}

func ResolveModules(fsys fs.FS, moduleIDs []string) (Resolved, error) {
	if len(moduleIDs) == 0 {
		return Resolved{}, fmt.Errorf("no modules selected")
	}
	config := map[string]any{}
	files := map[string]ResolvedFile{}
	var resolvedModules []string
	for _, moduleID := range moduleIDs {
		if _, err := LoadModuleManifest(fsys, moduleID); err != nil {
			return Resolved{}, err
		}
		dir := path.Join("modules", moduleID)
		fragment, err := readOptionalConfigFragment(fsys, dir, fmt.Sprintf("modules/%s/config.json", moduleID))
		if err != nil {
			return Resolved{}, err
		}
		if fragment != nil {
			config = jsonc.MergeObjects(config, fragment)
		}
		if err := collectFiles(fsys, path.Join(dir, "files"), fmt.Sprintf("modules/%s", moduleID), files); err != nil {
			return Resolved{}, err
		}
		resolvedModules = append(resolvedModules, moduleID)
	}
	if err := validateFileMap(files); err != nil {
		return Resolved{}, err
	}
	return Resolved{
		Modules: resolvedModules,
		Config:  config,
		Files:   files,
	}, nil
}

func TopLevelEntries(resolved Resolved) []string {
	present := map[string]bool{"opencode.json": true}
	for relative := range resolved.Files {
		segments := strings.Split(relative, "/")
		present[segments[0]] = true
	}
	var entries []string
	for _, entry := range ManagedEntries {
		if present[entry] {
			entries = append(entries, entry)
		}
	}
	return entries
}
