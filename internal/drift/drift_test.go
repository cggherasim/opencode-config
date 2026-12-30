package drift

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func TestDriftAndRecord(t *testing.T) {
	root := t.TempDir()
	component := filepath.Join(root, "components", "skills-overrides")
	overrideDir := filepath.Join(component, "files", "skills", "demo")
	if err := os.MkdirAll(overrideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(overrideDir, "SKILL.md"), []byte("local demo"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(component, "manifest.json")
	manifest := Manifest{
		Version: 1,
		Skills: map[string]ManifestSkill{
			"demo": {
				Source:        "example/demo",
				UpstreamPath:  "skills/demo",
				LocalChanges:  "test",
				SnapshotFiles: map[string]string{"SKILL.md": digest("upstream demo")},
			},
		},
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, data, 0o644); err != nil {
		t.Fatal(err)
	}

	upstream := filepath.Join(root, "upstream")
	if err := os.MkdirAll(filepath.Join(upstream, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(upstream, "demo", "SKILL.md"), []byte("upstream demo"), 0o644); err != nil {
		t.Fatal(err)
	}
	clean, err := Check(root, upstream, false, true)
	if err != nil || !clean.OK || len(clean.Messages) != 0 {
		t.Fatalf("expected clean result, got %#v, %v", clean, err)
	}

	if err := os.WriteFile(filepath.Join(upstream, "demo", "SKILL.md"), []byte("upstream changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(upstream, "demo", "NEW.md"), []byte("new file"), 0o644); err != nil {
		t.Fatal(err)
	}
	drifted, err := Check(root, upstream, false, false)
	if err != nil || drifted.OK || len(drifted.Drift) != 1 {
		t.Fatalf("expected drift, got %#v, %v", drifted, err)
	}
	if !reflect.DeepEqual(drifted.Drift[0].Changed, []string{"SKILL.md"}) || !reflect.DeepEqual(drifted.Drift[0].Added, []string{"NEW.md"}) {
		t.Fatalf("unexpected drift details: %#v", drifted.Drift[0])
	}

	recorded, err := Check(root, upstream, true, false)
	if err != nil || !recorded.OK || !reflect.DeepEqual(recorded.Recorded, []string{"demo"}) {
		t.Fatalf("record failed: %#v, %v", recorded, err)
	}
	again, err := Check(root, upstream, false, true)
	if err != nil || !again.OK {
		t.Fatalf("expected no drift after record: %#v, %v", again, err)
	}

	if err := os.RemoveAll(filepath.Join(upstream, "demo")); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(root, upstream, false, true); err == nil {
		t.Fatal("expected missing upstream error")
	}
}
