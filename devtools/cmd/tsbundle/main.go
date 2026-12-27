// Purpose: Build the pinned Microsoft TypeScript compiler with MECA's isolated entry point.
// Pattern: Build-time asset generator. The Go module cache is never modified.
// Usage: go -C devtools run ./cmd/tsbundle [-all]
// Related: devtools/cmd/tsbundle/worker.go, internal/tools/codemode/tscompiler/install.go.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Pin the Microsoft TypeScript compiler and its repository-level NOTICE.txt.
const module = "github.com/microsoft/TypeScript/tsc@v0.0.0-20261217180605-715a8bf8d11b"
const sum = "h1:JGjlWvVYa5UpBw82VU3QoTZ0jUZoODPbN/6xOrlmH1M="
const noticeSHA256 = "7550906c9fa208c0d6065cf510ef5d22f10ab3550184f60716c2b66b59e62966"
const output = "../internal/tools/codemode/tscompiler"

//go:embed worker.go worker_diagnostics.go
var worker embed.FS

func main() {
	all := flag.Bool("all", false, "build all supported distribution targets")
	flag.Parse()
	if err := generate(*all); err != nil {
		log.Fatal(err)
	}
}

func generate(all bool) error {
	work, err := os.MkdirTemp("", "meca-ts7-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	cmd := exec.Command("go", "mod", "download", "-json", module)
	cmd.Dir = work
	cmd.Stderr = os.Stderr
	body, err := cmd.Output()
	if err != nil {
		return err
	}
	var src struct{ Dir, Sum string }
	if err = json.Unmarshal(body, &src); err != nil {
		return err
	}
	if src.Sum != sum {
		return fmt.Errorf("unexpected TypeScript module checksum %q", src.Sum)
	}
	// The compiler APIs are internal to the upstream module. Compile our
	// entry point inside a disposable copy with its own locked dependencies.
	notice, err := os.ReadFile(filepath.Join(output, "NOTICE.txt"))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(notice)) != noticeSHA256 {
		return fmt.Errorf("update NOTICE.txt from the TypeScript repository root for %s", module)
	}
	for _, name := range []string{"LICENSE", "go.mod", "go.sum"} {
		b, err := os.ReadFile(filepath.Join(src.Dir, name))
		if err != nil {
			return err
		}
		if name == "LICENSE" {
			saved, err := os.ReadFile(filepath.Join(output, name))
			if err != nil || !bytes.Equal(b, saved) {
				return fmt.Errorf("update TypeScript %s from %s", name, module)
			}
			continue
		}
		if name == "go.sum" {
			pins, err := os.ReadFile("go.sum")
			if err != nil {
				return err
			}
			b = append(b, pins...)
		}
		if err = os.WriteFile(filepath.Join(work, name), b, 0600); err != nil {
			return err
		}
	}
	// Use this build module's verified dependency versions for the isolated worker.
	pins := exec.Command("go", "list", "-mod=readonly", "-m", "-f", "-require={{.Path}}@{{.Version}}",
		"github.com/zeebo/xxh3", "golang.org/x/sync", "golang.org/x/sys", "golang.org/x/text", "google.golang.org/protobuf")
	pins.Stderr = os.Stderr
	requirements, err := pins.Output()
	if err != nil {
		return err
	}
	edit := exec.Command("go", append([]string{"mod", "edit"}, strings.Fields(string(requirements))...)...)
	edit.Dir = work
	edit.Stderr = os.Stderr
	if err := edit.Run(); err != nil {
		return err
	}
	if err = os.CopyFS(filepath.Join(work, "internal"), os.DirFS(filepath.Join(src.Dir, "internal"))); err != nil {
		return err
	}
	if err = os.CopyFS(filepath.Join(work, "internal", "wire"), os.DirFS(filepath.Join(output, "wire"))); err != nil {
		return err
	}
	if err = os.CopyFS(work, worker); err != nil {
		return err
	}
	for _, target := range []struct{ os, arch string }{{"darwin", "arm64"}, {"linux", "amd64"}, {"linux", "arm64"}} {
		if !all {
			if target.os == runtime.GOOS && target.arch == runtime.GOARCH {
				return build(work, target.os, target.arch)
			}
			continue
		}
		if err := build(work, target.os, target.arch); err != nil {
			return err
		}
	}
	if !all {
		return fmt.Errorf("unsupported compiler target %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return nil
}

func build(dir, platform, arch string) error {
	if err := bundleWorkerd(platform + "_" + arch); err != nil {
		return err
	}
	if err := bundleRTK(platform + "_" + arch); err != nil {
		return err
	}
	if err := bundleSearch(platform + "_" + arch); err != nil {
		return err
	}
	name := "ts7_" + platform + "_" + arch
	path := filepath.Join(dir, "tsc")
	// Reconcile indirect requirements in the temporary copy for the pinned overrides.
	cmd := exec.Command("go", "build", "-mod=mod", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", path, "worker.go", "worker_diagnostics.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "CGO_ENABLED=0", "GOOS="+platform, "GOARCH="+arch)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(output, ".ts7-")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	zip := gzip.NewWriter(out)
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(zip, hash), in)
	if closeErr := zip.Close(); err == nil {
		err = closeErr
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(out.Name(), filepath.Join(output, name+".gz")); err != nil {
		return err
	}
	fmt.Println("Built", name)
	code := fmt.Sprintf("// Code generated by devtools/cmd/tsbundle. DO NOT EDIT.\npackage tscompiler\n\nimport _ \"embed\"\n\n//go:embed %s.gz\nvar compressed []byte\n\nconst digest = %q\n", name, fmt.Sprintf("%x", hash.Sum(nil)))
	return os.WriteFile(filepath.Join(output, name+".go"), []byte(code), 0644)
}
