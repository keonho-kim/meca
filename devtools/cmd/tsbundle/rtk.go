// Purpose: Pin the Apache-2.0 RTK OSS executable for each supported platform.
// Pattern: Checked release archive for the shared native runtime writer.
// Usage: tsbundle includes this filter for every distribution target.
// Related: devtools/cmd/tsbundle/search.go, internal/tools/rtk/pipe.go.
package main

func rtkFile(target string) asset {
	if _, win := windowsTargets[target]; win {
		return asset{"../internal/tools/rtk", "rtk", target, "rtk-ai/rtk/releases/download/v1.4.0/rtk-oss-x86_64-pc-windows-msvc.zip", "21b784caca5ade58b7db59ef91cd57d6ba453fe16f4416d47351526b0f65ae37"}
	}
	digest := map[string]string{
		"darwin_arm64": "a8914701b8b7406924b48f2427e819c79fc6e0a56c7f4ef871301cf4fe1b56cc",
		"linux_amd64":  "73a40ba6c7a1c4d2dc92f59976dfb043203e52d714d20efc906297a254a7a838",
		"linux_arm64":  "0e36be83aaffe3e7d035547b5c7bd496c27c9b1d0956353ed47fcae39f9f3f08",
	}[target]
	return asset{"../internal/tools/rtk", "rtk", target, "rtk-ai/rtk/releases/download/v1.4.0/rtk-oss-" + targets[target].triple + ".tar.gz", digest}
}
