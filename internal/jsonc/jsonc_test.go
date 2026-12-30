package jsonc

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseJSONC(t *testing.T) {
	value, err := ParseObject([]byte(`{
		// comment
		"a": 1,
		"b": ["x", "y",],
	}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]any{
		"a": json.Number("1"),
		"b": []any{"x", "y"},
	}
	if !reflect.DeepEqual(value, expected) {
		t.Fatalf("unexpected parse result: %#v", value)
	}
	if _, err := Parse([]byte(`{"a": }`), "test"); err == nil {
		t.Fatal("expected invalid JSONC to fail")
	}
}

func TestMerge(t *testing.T) {
	base := map[string]any{
		"a":        json.Number("1"),
		"nested":   map[string]any{"x": json.Number("1"), "y": json.Number("2")},
		"list":     []any{json.Number("1"), json.Number("2")},
		"removeMe": "value",
	}
	overlay := map[string]any{
		"nested":   map[string]any{"y": json.Number("3"), "z": json.Number("4")},
		"list":     []any{json.Number("9")},
		"removeMe": nil,
		"added":    true,
	}
	merged, ok := Merge(base, overlay).(map[string]any)
	if !ok {
		t.Fatal("merge did not return an object")
	}
	expected := map[string]any{
		"a":      json.Number("1"),
		"nested": map[string]any{"x": json.Number("1"), "y": json.Number("3"), "z": json.Number("4")},
		"list":   []any{json.Number("9")},
		"added":  true,
	}
	if !reflect.DeepEqual(merged, expected) {
		t.Fatalf("unexpected merge result: %#v", merged)
	}
	if nested := base["nested"].(map[string]any); nested["y"] != json.Number("2") {
		t.Fatal("merge mutated base")
	}
}
