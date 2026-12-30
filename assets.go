package opencodekit

import (
	"embed"
	"regexp"
	"runtime/debug"
	"strings"
)

// Assets contains the built-in components and profiles.
//
//go:embed components profiles
var Assets embed.FS

// Version is overridden at release build time via -ldflags. Local builds report
// "dev" unless a tagged module version is available from Go build info.
var Version = "dev"

var (
	releaseVersionPattern = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	pseudoVersionPattern  = regexp.MustCompile(`(?:^|[.-])20[0-9]{12,}(?:[.-]|$)`)
)

// EffectiveVersion returns the release version for release builds, the tagged
// module version for `go install ...@vX.Y.Z`, or "dev" for local builds.
func EffectiveVersion() string {
	if Version != "" && Version != "dev" {
		return strings.TrimPrefix(Version, "v")
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		v := info.Main.Version
		if releaseVersionPattern.MatchString(v) && !strings.Contains(v, "+") && !pseudoVersionPattern.MatchString(v) {
			return strings.TrimPrefix(v, "v")
		}
	}
	return "dev"
}
