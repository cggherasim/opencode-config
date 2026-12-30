package jsonc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/tailscale/hujson"
)

func Parse(data []byte, label string) (any, error) {
	standardized, err := hujson.Standardize(data)
	if err != nil {
		return nil, fmt.Errorf("invalid %s: %w", label, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(standardized))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", label, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("invalid %s: trailing JSON value", label)
		}
		return nil, fmt.Errorf("invalid %s: %w", label, err)
	}
	return value, nil
}

func ParseObject(data []byte, label string) (map[string]any, error) {
	value, err := Parse(data, label)
	if err != nil {
		return nil, err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must contain a JSON object at the top level", label)
	}
	return object, nil
}

func IsObject(value any) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	return object, ok
}

func clone(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			result[key] = clone(item)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, item := range typed {
			result[index] = clone(item)
		}
		return result
	default:
		return typed
	}
}

// Merge applies JSON merge-patch semantics: objects merge recursively, arrays
// and primitives replace, and null deletes a key.
func Merge(base any, overlay any) any {
	if overlay == nil {
		return nil
	}
	overlayObject, ok := overlay.(map[string]any)
	if !ok {
		return clone(overlay)
	}
	result := map[string]any{}
	if baseObject, ok := base.(map[string]any); ok {
		for key, value := range baseObject {
			result[key] = clone(value)
		}
	}
	for key, value := range overlayObject {
		if value == nil {
			delete(result, key)
			continue
		}
		result[key] = Merge(result[key], value)
	}
	return result
}

func MergeObjects(base map[string]any, overlay map[string]any) map[string]any {
	merged, ok := Merge(base, overlay).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return merged
}

func Stringify(config map[string]any) ([]byte, error) {
	output, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(output, '\n'), nil
}
