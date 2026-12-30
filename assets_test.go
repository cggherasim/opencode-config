package opencodekit

import "testing"

func TestEffectiveVersion(t *testing.T) {
	for _, test := range []struct {
		name         string
		version      string
		buildVersion string
		expected     string
	}{
		{name: "ldflags with v", version: "v1.2.3", expected: "1.2.3"},
		{name: "ldflags without v", version: "1.2.3", expected: "1.2.3"},
		{name: "prerelease", version: "0.2.0-alpha.1", expected: "0.2.0-alpha.1"},
		{name: "tagged go install", version: "dev", buildVersion: "v1.2.3", expected: "1.2.3"},
		{name: "devel build", version: "dev", buildVersion: "(devel)", expected: "dev"},
		{name: "pseudo version", version: "dev", buildVersion: "v0.0.0-20261230162111-3dd9f591ce48+dirty", expected: "dev"},
		{name: "empty build version", version: "dev", buildVersion: "", expected: "dev"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := effectiveVersion(test.version, test.buildVersion); got != test.expected {
				t.Fatalf("effectiveVersion(%q, %q) = %q, want %q", test.version, test.buildVersion, got, test.expected)
			}
		})
	}
}
