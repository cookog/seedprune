// Package version reports the build version of seedprune.
//
// The version is derived automatically from the Go build info, so:
//
//   - `go install github.com/cookog/seedprune/cmd/seedprune@v1.2.3` reports v1.2.3
//   - `go build` from a working tree reports "dev" (no version is stamped)
//
// It can also be stamped explicitly at build time:
//
//	go build -ldflags "-X github.com/cookog/seedprune/internal/version.version=v1.2.3"
package version

import (
	"runtime/debug"
	"strings"
)

// Settable via -ldflags "-X github.com/cookog/seedprune/internal/version.<key>=<value>".
var (
	version   = ""
	commit    = ""
	buildDate = ""
)

// Version returns the effective version string: the ldflags override if
// stamped, the module version from build info (e.g. "v1.2.3" from
// `go install ...@v1.2.3`), or "dev".
func Version() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		v := strings.TrimSuffix(bi.Main.Version, "+dirty")
		// "v0.0.0-<timestamp>-<sha>" is the pseudo-version Go stamps into
		// builds from a git repo with no tags — treat that as a dev build.
		if !strings.HasPrefix(v, "v0.0.0-") {
			return v
		}
	}
	return "dev"
}

// String returns the full version line printed by --version, e.g.
// "seedprune v1.2.3 (abc1234, 2026-12-01T12:00:00Z)".
func String() string {
	v := Version()
	if commit == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" && len(s.Value) >= 7 {
					commit = s.Value[:7]
					break
				}
			}
		}
	}
	parts := []string{"seedprune", v}
	if commit != "" {
		parts = append(parts, commit)
	}
	if buildDate != "" {
		parts = append(parts, buildDate)
	}
	return strings.Join(parts, " ")
}
