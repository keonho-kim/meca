// Purpose: Verify official workerd releases and embed the platform executable.
// Pattern: Pinned build asset alongside the TypeScript and search workers.
// Usage: tsbundle uses workerdFile for every release target.
// Related: devtools/cmd/tsbundle/search.go, internal/tools/codemode/workerd/install.go.
package main

const workerRelease = "1.20261223.1"
const workerDir = "../internal/tools/codemode/workerd"

func workerdFile(target string) asset {
	if _, win := windowsTargets[target]; win {
		return asset{workerDir, "worker", target, "cloudflare/workerd/releases/download/v" + workerRelease + "/workerd-windows-64.gz", "eeb88a1eced0f471bf604881aa5d57a2a46b97f70e993ac6aa5106878c63415d"}
	}
	a := map[string]struct{ name, digest string }{
		"darwin_arm64": {"darwin-arm64", "aeb93fc5c47838fe97735bbfbbc5c91899227b5a5be59db6a9be8e42289f317c"},
		"linux_amd64":  {"linux-64", "2e748c9b469139bd740d01a7ed9cadc6b54f071c5e371b72921a7efe48ac4dc6"},
		"linux_arm64":  {"linux-arm64", "6c6e315297d1d40b2a3d663ff5f380e84d53681b67944223d21250b624b42098"},
	}[target]
	return asset{workerDir, "worker", target, "cloudflare/workerd/releases/download/v" + workerRelease + "/workerd-" + a.name + ".gz", a.digest}
}
