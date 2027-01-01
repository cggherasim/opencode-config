package schema

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/cggherasim/opencode-kit/internal/jsonc"
)

type regexp2Adapter regexp2.Regexp

func (re *regexp2Adapter) MatchString(s string) bool {
	matched, _ := (*regexp2.Regexp)(re).MatchString(s)
	return matched
}

func (re *regexp2Adapter) String() string {
	return (*regexp2.Regexp)(re).String()
}

func compileRegexp(pattern string) (jsonschema.Regexp, error) {
	re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	return (*regexp2Adapter)(re), nil
}

type LoadedSchema struct {
	URL       string
	Doc       any
	Externals map[string]any
}

func fetchURL(rawURL string) ([]byte, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "opencode-kit")
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return body, nil
}

func parseSchemaJSON(data []byte, label string) (any, error) {
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		// Fall back to the JSONC parser so comments/trailing commas in local
		// schema fixtures are accepted too.
		parsed, jsoncErr := jsonc.Parse(data, label)
		if jsoncErr != nil {
			return nil, fmt.Errorf("invalid schema %s: %w", label, err)
		}
		return parsed, nil
	}
	return value, nil
}

func collectRefs(value any, refs map[string]bool) {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if key == "$ref" {
				if ref, ok := item.(string); ok {
					refs[ref] = true
				}
				continue
			}
			collectRefs(item, refs)
		}
	case []any:
		for _, item := range typed {
			collectRefs(item, refs)
		}
	}
}

func filePathFromURL(parsed *url.URL) string {
	path := parsed.Path
	if runtime.GOOS == "windows" {
		if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		if parsed.Host != "" && parsed.Host != "localhost" {
			path = "//" + parsed.Host + path
		}
	}
	return filepath.FromSlash(path)
}

func fileURL(path string) string {
	path = filepath.ToSlash(path)
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(path, "/")}).String()
}

func Load(source string) (*LoadedSchema, error) {
	parsedSource, err := url.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("invalid schema source %s: %w", source, err)
	}
	isRemote := parsedSource.Scheme == "http" || parsedSource.Scheme == "https"
	var data []byte
	var rootURL string
	if isRemote {
		data, err = fetchURL(source)
		if err != nil {
			return nil, fmt.Errorf("could not fetch schema from %s: %w", source, err)
		}
		rootURL = source
	} else {
		filePath := source
		if parsedSource.Scheme == "file" {
			filePath = filePathFromURL(parsedSource)
		}
		data, err = os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("could not read schema file %s: %w", source, err)
		}
		abs, err := filepath.Abs(filePath)
		if err != nil {
			return nil, fmt.Errorf("could not resolve schema path %s: %w", source, err)
		}
		rootURL = fileURL(abs)
	}
	doc, err := parseSchemaJSON(data, "schema "+source)
	if err != nil {
		return nil, err
	}
	if rootObject, ok := doc.(map[string]any); ok {
		if id, ok := rootObject["$id"].(string); ok && id != "" {
			if parsedID, parseErr := url.Parse(id); parseErr == nil {
				if parsedID.IsAbs() {
					rootURL = id
				}
			}
		}
	}

	loaded := &LoadedSchema{URL: rootURL, Doc: doc, Externals: map[string]any{}}
	visited := map[string]bool{rootURL: true}
	var queue []struct {
		base string
		doc  any
	}
	queue = append(queue, struct {
		base string
		doc  any
	}{rootURL, doc})
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		refs := map[string]bool{}
		collectRefs(current.doc, refs)
		for ref := range refs {
			if strings.HasPrefix(ref, "#") {
				continue
			}
			baseURL, parseErr := url.Parse(current.base)
			if parseErr != nil {
				continue
			}
			refURL, parseErr := url.Parse(ref)
			if parseErr != nil {
				continue
			}
			resolved := baseURL.ResolveReference(refURL)
			fragmentless := *resolved
			fragmentless.Fragment = ""
			key := fragmentless.String()
			if resolved.Scheme != "http" && resolved.Scheme != "https" {
				continue
			}
			if visited[key] {
				continue
			}
			visited[key] = true
			externalData, fetchErr := fetchURL(key)
			if fetchErr != nil {
				return nil, fmt.Errorf("could not fetch referenced schema %s: %w", key, fetchErr)
			}
			externalDoc, parseErr := parseSchemaJSON(externalData, "referenced schema "+key)
			if parseErr != nil {
				return nil, parseErr
			}
			loaded.Externals[key] = externalDoc
			queue = append(queue, struct {
				base string
				doc  any
			}{key, externalDoc})
		}
	}
	return loaded, nil
}

func Validate(config any, loaded *LoadedSchema) (bool, []string, error) {
	if loaded == nil {
		return false, nil, fmt.Errorf("schema is required")
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseRegexpEngine(compileRegexp)
	if err := compiler.AddResource(loaded.URL, loaded.Doc); err != nil {
		return false, nil, fmt.Errorf("invalid JSON schema: %w", err)
	}
	for externalURL, externalDoc := range loaded.Externals {
		if err := compiler.AddResource(externalURL, externalDoc); err != nil {
			return false, nil, fmt.Errorf("invalid referenced schema %s: %w", externalURL, err)
		}
	}
	compiled, err := compiler.Compile(loaded.URL)
	if err != nil {
		return false, nil, fmt.Errorf("invalid JSON schema: %w", err)
	}
	if err := compiled.Validate(config); err != nil {
		var lines []string
		for _, line := range strings.Split(strings.TrimSpace(err.Error()), "\n") {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
		if len(lines) == 0 {
			lines = []string{err.Error()}
		}
		return false, lines, nil
	}
	return true, nil, nil
}
