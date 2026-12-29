// Purpose: Select the pinned helper and construct versioned official Chrome distribution paths.
// Pattern: Platform distribution manifest.
// Usage: Ensure selects the helper; Stable discovery selects a Chrome version for its platform.
// Related: internal/tools/browser/runtime/install.go, docs/codemode.md.
package runtime

import (
	"os"
	"path/filepath"
	"runtime"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

const AgentVersion = "0.45.1"

type asset struct {
	name, url, digest, executable, version string
	zip                                    bool
}

func agentAsset(goos, arch string, musl bool) (asset, error) {
	target := goos + "-" + arch
	if arch == "amd64" {
		target = goos + "-x64"
	}
	if goos == "linux" && musl {
		target = "linux-musl-" + arch
		if arch == "amd64" {
			target = "linux-musl-x64"
		}
	}
	if goos == "windows" && (arch == "amd64" || arch == "arm64") {
		return asset{name: "agent-browser-" + AgentVersion + "-win32-x64", url: "https://github.com/vercel-labs/agent-browser/releases/download/v" + AgentVersion + "/agent-browser-win32-x64.exe", digest: "a90d64f8b010b0fcba570b4835ccbf8e5b6ca3b0ac9bc325ecb03fa96b19fa29", executable: "agent-browser.exe"}, nil
	}
	hashes := map[string]string{
		"darwin-arm64":     "2d066f18d715ef7e89eb5bd4026cd2a266e9532c9e1dcd07fe018bdf87183fc7",
		"darwin-x64":       "8bedfd15ffc822f171ea835272d2afb0524489ecbf1204ea4d52d8c8dcf17e7b",
		"linux-arm64":      "dfb777dc8730ed24ddbb9f832265307d3027c302660a04bd6c83f60fc7dc78c3",
		"linux-x64":        "02a8212b11c45807eea77cee4dd3cd394f5b7574106d3b7f9d289fc23b934603",
		"linux-musl-arm64": "e3557e14509dcdb6cbdc18d8c740a1dd95470e185d54ee555aea28c2164d8c5d",
		"linux-musl-x64":   "34c35e3092926ac095dc36a1772980463a1d10012d2a93699bc253869b013a55",
	}
	hash := hashes[target]
	if hash == "" {
		return asset{}, fault.Errorf(diag.BrowserUnsupported, target)
	}
	return asset{name: "agent-browser-" + AgentVersion + "-" + target, url: "https://github.com/vercel-labs/agent-browser/releases/download/v" + AgentVersion + "/agent-browser-" + target, digest: hash, executable: "agent-browser"}, nil
}

func chromeAsset(goos, arch, version string) (asset, error) {
	platform := map[string]string{"darwin/arm64": "mac-arm64", "darwin/amd64": "mac-x64", "linux/amd64": "linux64", "linux/arm64": "linux-arm64", "windows/amd64": "win64", "windows/arm64": "win64"}[goos+"/"+arch]
	if platform == "" {
		return asset{}, fault.Errorf(diag.BrowserUnsupported, goos+"/"+arch)
	}
	if !validVersion(version) {
		return asset{}, fault.Errorf(diag.BrowserStableMetadata)
	}
	executable := "chrome-" + platform + "/chrome"
	if goos == "windows" {
		executable += ".exe"
	}
	if goos == "darwin" {
		executable = "chrome-" + platform + "/Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"
	}
	return asset{name: "chrome-" + version + "-" + platform, version: version, url: "https://storage.googleapis.com/chrome-for-testing-public/" + version + "/" + platform + "/chrome-" + platform + ".zip", executable: executable, zip: true}, nil
}

func hostAgent() (asset, error) {
	musl, _ := filepath.Glob("/lib/ld-musl-*.so.1")
	return agentAsset(runtime.GOOS, runtime.GOARCH, len(musl) > 0)
}
func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && filemeta.Executable(info)
}
