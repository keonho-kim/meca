// Purpose: Pin and embed the two native search executables for each release target.
// Pattern: Build-time archive verification and extraction.
// Usage: tsbundle calls bundleSearch for the same targets as TypeScript.
// Related: internal/tools/searchbin/search.go, scripts/test/check.sh.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const searchDir = "../internal/tools/searchbin"

type searchTarget struct{ triple, rg, ast string }

var targets = map[string]searchTarget{
	"darwin_arm64": {"aarch64-apple-darwin", "5a145656d5067144001bfce6648767fd3254599aa736f1ffdb7fb907760b8ca1", "84f40ecf1732d4c3adf62a1a5e4b4d02f825f05cf82acdfcd71a85e7100fea2c"},
	"linux_arm64":  {"aarch64-unknown-linux-musl", "374f1886be881e8e8683d7107278f7af1b6017fda75eb97de71f5783f42b0110", "f69f77886e2facaf1ef953566f2dc50cbdc8a6ee0f491d77bbb213443fc7113b"},
	"linux_amd64":  {"x86_64-unknown-linux-musl", "54268ab4643c00a290a29b0086066d64b3f56236dd805ec64629a86f9bd29fd0", "d45e3e09868fe7feda84a8d3ea507529c651b5a251e4a39b628a4030180b02e1"},
}

// Windows is an explicit source build, outside the release matrix.
var windowsTargets = map[string]searchTarget{
	"windows_amd64": {"x86_64-pc-windows-msvc", "f418ae83e63046a94a7b5f3a44bf3a169f66e689164856ecee02547131c73931", "815abb95d923b4468dc5cae419b8e5af337de2622711cff51545539294114295"},
	"windows_arm64": {"aarch64-pc-windows-msvc", "3302ede09745d33ca2b287bf3c6434c54cb35c3b408a7d3a265939961add5a1a", "6b7802e86c7a954222471320ddcceea1937d8f1932667bec2e0a0dbd815d9de5"},
}

func nativeFiles(target string) []asset {
	t := targets[target]
	ext := ".tar.gz"
	if win, ok := windowsTargets[target]; ok {
		t = win
		ext = ".zip"
	}
	astTarget := strings.Replace(t.triple, "-linux-musl", "-linux-gnu", 1)
	return []asset{
		workerdFile(target), rtkFile(target),
		{searchDir, "rg", target, "BurntSushi/ripgrep/releases/download/16.0.0/ripgrep-16.0.0-" + t.triple + ext, t.rg},
		{searchDir, "ast", target, "ast-grep/ast-grep/releases/download/0.51.4/app-" + astTarget + ".zip", t.ast},
	}
}

func fetch(a asset) error {
	raw, err := archive(a.url, a.digest)
	if err != nil {
		return err
	}
	if a.name == "worker" {
		return replace(a.path(), func(w io.Writer) error { _, err := w.Write(raw); return err })
	}
	file, err := executable(raw, a)
	if err != nil {
		return err
	}
	defer file.Close()
	return compressFile(a, file)
}

func archive(url, digest string) ([]byte, error) {
	verify := func(data []byte) bool { return fmt.Sprintf("%x", sha256.Sum256(data)) == digest }
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(cache, "meca-build", digest)
	if raw, err := os.ReadFile(path); err == nil && verify(raw) {
		return raw, nil
	}
	client := http.Client{Timeout: 90 * time.Second}
	resp, err := client.Get("https://github.com/" + url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if !verify(raw) {
		return nil, fmt.Errorf("checksum mismatch: %s", url)
	}
	if os.MkdirAll(filepath.Dir(path), 0700) == nil {
		_ = os.WriteFile(path, raw, 0600)
	}
	return raw, nil
}

func executable(raw []byte, a asset) (io.ReadCloser, error) {
	name := a.name
	if strings.HasSuffix(a.url, ".zip") {
		if name == "ast" {
			name = "ast-grep"
		}
		if _, win := windowsTargets[a.target]; win {
			name += ".exe"
		}
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			return nil, err
		}
		for _, f := range z.File {
			if filepath.Base(f.Name) == name && f.Mode().IsRegular() {
				return f.Open()
			}
		}
		return nil, fmt.Errorf("missing %s in release", name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			gz.Close()
			return nil, fmt.Errorf("missing %s: %w", name, err)
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == name {
			return struct {
				io.Reader
				io.Closer
			}{tr, gz}, nil
		}
	}
}
