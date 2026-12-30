package opencodekit

import "embed"

// Assets contains the built-in components and profiles.
//
//go:embed components profiles
var Assets embed.FS

// Version is the CLI version. Release builds can override it with -ldflags.
var Version = "0.1.0"
