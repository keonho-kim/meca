//go:build !windows

// Purpose: Build platform and distribution metadata fixtures for release preflight failures.
// Pattern: Deterministic executable metadata fixture.
// Usage: TestPublishRelease writes these into offline archive fixtures.
// Related: scripts/release/publish_test.go, scripts/release/artifacts.sh.
package release

import "strings"

func releaseMetadata(platform, mode string) string {
	tags := "godbus_no_tcp"
	if mode == "extra build tags" {
		tags = "first," + tags + ",last"
	}
	parts := strings.Split(platform, "_")
	system := parts[0]
	if system == "macos" {
		system = "darwin"
	}
	architecture, cgo := parts[1], "0"
	if platform == "macos_arm64" {
		switch mode {
		case "missing build tag":
			return "fixture without build settings\n"
		case "lookalike build tag":
			tags = "prefix_godbus_no_tcp,godbus_no_tcp_suffix"
		case "unreadable build metadata":
			return "invalid executable\n"
		case "wrong variant tag":
			tags = "godbus_no_tcp,tui"
		case "conflicting tags":
			tags = "godbus_no_tcp,tui,server"
		case "desktop variant":
			tags = "godbus_no_tcp,desktop"
		case "wrong platform":
			architecture = "amd64"
		case "CGO enabled":
			cgo = "1"
		}
	}
	return "\tbuild\t-tags=" + tags + "\n\tbuild\tGOOS=" + system + "\n\tbuild\tGOARCH=" + architecture + "\n\tbuild\tCGO_ENABLED=" + cgo + "\n"
}
