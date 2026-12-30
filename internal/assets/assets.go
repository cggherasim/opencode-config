package assets

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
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

type ProfileManifest struct {
	Name        string
	Description string
	Extends     string
	Components  []string
}

type ComponentManifest struct {
	Name        string
	Description string
}

type ResolvedFile struct {
	Data []byte
	Mode fs.FileMode
}

type ResolvedProfile struct {
	Profile      string
	ProfileChain []string
	Components   []string
	Config       map[string]any
	Files        map[string]ResolvedFile
}

type ProfileSummary struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Extends     string   `json:"extends,omitempty"`
	Components  []string `json:"components"`
}

type operation struct {
	kind string
	id   string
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

func readMetadataFile(fsys fs.FS, dir, baseName, label string) ([]byte, error) {
	jsonPath := path.Join(dir, baseName+".json")
	jsoncPath := path.Join(dir, baseName+".jsonc")
	_, jsonErr := fs.Stat(fsys, jsonPath)
	_, jsoncErr := fs.Stat(fsys, jsoncPath)
	hasJSON := jsonErr == nil
	hasJSONC := jsoncErr == nil
	if hasJSON && hasJSONC {
		return nil, fmt.Errorf("both %s.json and %s.jsonc exist in %s", baseName, baseName, dir)
	}
	if !hasJSON && !hasJSONC {
		return nil, fmt.Errorf("missing %s.json or %s.jsonc in %s", baseName, baseName, dir)
	}
	filePath := jsonPath
	if hasJSONC {
		filePath = jsoncPath
	}
	data, err := fs.ReadFile(fsys, filePath)
	if err != nil {
		return nil, err
	}
	_ = label
	return data, nil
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

func LoadProfileManifest(fsys fs.FS, profileID string) (ProfileManifest, error) {
	if err := validateID(profileID, "profile"); err != nil {
		return ProfileManifest{}, err
	}
	dir := path.Join("profiles", profileID)
	info, err := fs.Stat(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) || err != nil || !info.IsDir() {
		return ProfileManifest{}, fmt.Errorf("profile not found: %s", profileID)
	}
	data, err := readMetadataFile(fsys, dir, "profile", fmt.Sprintf("profiles/%s/profile.json", profileID))
	if err != nil {
		return ProfileManifest{}, err
	}
	raw, err := jsonc.ParseObject(data, fmt.Sprintf("profiles/%s/profile.json", profileID))
	if err != nil {
		return ProfileManifest{}, err
	}
	if err := validateKnownKeys(raw, []string{"name", "description", "extends", "components"}, fmt.Sprintf("profile %q", profileID)); err != nil {
		return ProfileManifest{}, err
	}
	var manifest ProfileManifest
	if name, exists, err := optionalString(raw, "name"); err != nil {
		return ProfileManifest{}, fmt.Errorf("profile %q name must be a string", profileID)
	} else if exists {
		if name != profileID {
			return ProfileManifest{}, fmt.Errorf("profile %q name must match its directory", profileID)
		}
		manifest.Name = name
	}
	if description, exists, err := optionalString(raw, "description"); err != nil {
		return ProfileManifest{}, fmt.Errorf("profile %q description must be a string", profileID)
	} else if exists {
		manifest.Description = description
	}
	if extends, exists, err := optionalString(raw, "extends"); err != nil {
		return ProfileManifest{}, fmt.Errorf("profile %q extends must be a string", profileID)
	} else if exists {
		manifest.Extends = extends
	}
	if componentsRaw, exists := raw["components"]; exists {
		list, ok := componentsRaw.([]any)
		if !ok {
			return ProfileManifest{}, fmt.Errorf("profile %q components must be an array of strings", profileID)
		}
		for _, item := range list {
			text, ok := item.(string)
			if !ok {
				return ProfileManifest{}, fmt.Errorf("profile %q components must be an array of strings", profileID)
			}
			manifest.Components = append(manifest.Components, text)
		}
	}
	return manifest, nil
}

func ListProfiles(fsys fs.FS) ([]ProfileSummary, error) {
	names, err := listDirectories(fsys, "profiles")
	if err != nil {
		return nil, err
	}
	summaries := make([]ProfileSummary, 0, len(names))
	for _, name := range names {
		manifest, err := LoadProfileManifest(fsys, name)
		if err != nil {
			return nil, err
		}
		components := append([]string{}, manifest.Components...)
		if components == nil {
			components = []string{}
		}
		summaries = append(summaries, ProfileSummary{
			Name:        name,
			Description: manifest.Description,
			Extends:     manifest.Extends,
			Components:  components,
		})
	}
	return summaries, nil
}

func LoadComponentManifest(fsys fs.FS, componentID string) (ComponentManifest, error) {
	if err := validateID(componentID, "component"); err != nil {
		return ComponentManifest{}, err
	}
	dir := path.Join("components", componentID)
	info, err := fs.Stat(fsys, dir)
	if errors.Is(err, fs.ErrNotExist) || err != nil || !info.IsDir() {
		return ComponentManifest{}, fmt.Errorf("component not found: %s", componentID)
	}
	data, err := readMetadataFile(fsys, dir, "component", fmt.Sprintf("components/%s/component.json", componentID))
	if err != nil {
		return ComponentManifest{}, err
	}
	raw, err := jsonc.ParseObject(data, fmt.Sprintf("components/%s/component.json", componentID))
	if err != nil {
		return ComponentManifest{}, err
	}
	if err := validateKnownKeys(raw, []string{"name", "description"}, fmt.Sprintf("component %q", componentID)); err != nil {
		return ComponentManifest{}, err
	}
	var manifest ComponentManifest
	if name, exists, err := optionalString(raw, "name"); err != nil {
		return ComponentManifest{}, fmt.Errorf("component %q name must be a string", componentID)
	} else if exists {
		if name != componentID {
			return ComponentManifest{}, fmt.Errorf("component %q name must match its directory", componentID)
		}
		manifest.Name = name
	}
	if description, exists, err := optionalString(raw, "description"); err != nil {
		return ComponentManifest{}, fmt.Errorf("component %q description must be a string", componentID)
	} else if exists {
		manifest.Description = description
	}
	return manifest, nil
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
			return fmt.Errorf("invalid file path in resolved profile: %s", relative)
		}
		segments := strings.Split(relative, "/")
		for _, segment := range segments {
			if segment == "" || segment == "." || segment == ".." {
				return fmt.Errorf("invalid file path in resolved profile: %s", relative)
			}
		}
		if relative == "opencode.json" {
			return fmt.Errorf("component files may not provide opencode.json; use a config fragment instead")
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
				return fmt.Errorf("file/directory conflict in resolved profile: %q and %q", prefix, relative)
			}
		}
	}
	return nil
}

func ResolveProfile(fsys fs.FS, profileID string) (ResolvedProfile, error) {
	var operations []operation
	var profileChain []string
	var activeStack []string

	var visitProfile func(string) error
	visitProfile = func(id string) error {
		for _, active := range activeStack {
			if active == id {
				return fmt.Errorf("profile inheritance cycle: %s -> %s", strings.Join(activeStack, " -> "), id)
			}
		}
		manifest, err := LoadProfileManifest(fsys, id)
		if err != nil {
			return err
		}
		activeStack = append(activeStack, id)
		if manifest.Extends != "" {
			if err := visitProfile(manifest.Extends); err != nil {
				return err
			}
		}
		for _, component := range manifest.Components {
			if _, err := LoadComponentManifest(fsys, component); err != nil {
				return err
			}
			operations = append(operations, operation{kind: "component", id: component})
		}
		operations = append(operations, operation{kind: "profile", id: id})
		profileChain = append(profileChain, id)
		activeStack = activeStack[:len(activeStack)-1]
		return nil
	}

	if err := visitProfile(profileID); err != nil {
		return ResolvedProfile{}, err
	}

	config := map[string]any{}
	files := map[string]ResolvedFile{}
	var components []string

	for _, op := range operations {
		if op.kind == "component" {
			dir := path.Join("components", op.id)
			fragment, err := readOptionalConfigFragment(fsys, dir, fmt.Sprintf("components/%s/config.json", op.id))
			if err != nil {
				return ResolvedProfile{}, err
			}
			if fragment != nil {
				config = jsonc.MergeObjects(config, fragment)
			}
			if err := collectFiles(fsys, path.Join(dir, "files"), fmt.Sprintf("components/%s", op.id), files); err != nil {
				return ResolvedProfile{}, err
			}
			components = append(components, op.id)
		} else {
			dir := path.Join("profiles", op.id)
			fragment, err := readOptionalConfigFragment(fsys, dir, fmt.Sprintf("profiles/%s/config.json", op.id))
			if err != nil {
				return ResolvedProfile{}, err
			}
			if fragment != nil {
				config = jsonc.MergeObjects(config, fragment)
			}
			if err := collectFiles(fsys, path.Join(dir, "files"), fmt.Sprintf("profiles/%s", op.id), files); err != nil {
				return ResolvedProfile{}, err
			}
		}
	}

	if err := validateFileMap(files); err != nil {
		return ResolvedProfile{}, err
	}

	return ResolvedProfile{
		Profile:      profileID,
		ProfileChain: profileChain,
		Components:   components,
		Config:       config,
		Files:        files,
	}, nil
}

func TopLevelEntries(resolved ResolvedProfile) []string {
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
