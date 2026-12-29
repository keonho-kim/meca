// Purpose: Bind compressed assets to build inputs, platform and executable digest.
// Pattern: Content-based validation with atomic receipt replacement.
// Usage: The generator checks each asset before preparing a compiler or a download.
// Related: devtools/cmd/tsbundle/main.go, devtools/cmd/tsbundle/assets.go.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func fingerprint(group string) (string, error) {
	paths := []string{"cmd/tsbundle/main.go", "cmd/tsbundle/assets.go", "cmd/tsbundle/cache.go"}
	if group == "compiler" {
		paths = append(paths, "cmd/tsbundle/compiler.go", "cmd/tsbundle/deps.go", "cmd/tsbundle/worker.go", "cmd/tsbundle/worker_diagnostics.go",
			"go.mod", "go.sum", output+"/LICENSE", output+"/NOTICE.txt")
		wire, err := filepath.Glob(output + "/wire/*")
		if err != nil || len(wire) == 0 {
			return "", fmt.Errorf("missing compiler wire inputs")
		}
		paths = append(paths, wire...)
	} else {
		paths = append(paths, "cmd/tsbundle/search.go", "cmd/tsbundle/rtk.go", "cmd/tsbundle/workerd.go")
	}
	hash := sha256.New()
	fmt.Fprintln(hash, group, runtime.Version())
	if group == "compiler" {
		options, err := exec.Command("go", "env", "GOEXPERIMENT", "GOFIPS140").Output()
		if err != nil {
			return "", err
		}
		hash.Write(options)
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%s %x\n", path, sha256.Sum256(b))
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (a asset) receipt() string {
	group := "native"
	if a.name == "ts7" {
		group = "compiler"
	}
	return filepath.Join("../.cache/tsbundle", group, filepath.Base(a.path())+".sum")
}

func (a asset) checksum(key, raw string) (string, error) {
	file, err := os.Open(a.path())
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	fmt.Fprintln(h, key, a.name, a.target, raw)
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (a asset) cached(key string) string {
	b, err := os.ReadFile(a.receipt())
	if err != nil {
		return ""
	}
	raw, sum, ok := strings.Cut(string(b), " ")
	if !ok || len(raw) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return ""
	}
	if actual, err := a.checksum(key, raw); err != nil || actual != sum {
		return ""
	}
	return raw
}

// A newly built target is checked before its receipt is published. Later hits
// validate the exact compressed bytes without expanding hundreds of MiB.
func (a asset) record(key string) (string, error) {
	f, err := os.Open(a.path())
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	hash := sha256.New()
	var header [20]byte
	if _, err := io.ReadFull(io.TeeReader(gz, hash), header[:]); err != nil {
		return "", err
	}
	if _, win := windowsTargets[a.target]; win {
		// The upstream Windows worker and RTK ship as x64, including on Windows on Arm.
		machine := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
		if a.target == "windows_arm64" && a.name != "worker" && a.name != "rtk" {
			machine = pe.IMAGE_FILE_MACHINE_ARM64
		}
		var dos [64]byte
		copy(dos[:], header[:])
		in := io.TeeReader(gz, hash)
		if _, err = io.ReadFull(in, dos[len(header):]); err != nil {
			return "", err
		}
		offset := binary.LittleEndian.Uint32(dos[60:])
		if string(dos[:2]) != "MZ" || offset < 64 || offset > 1<<20 {
			return "", fmt.Errorf("invalid DOS header for %s", a.path())
		}
		if _, err = io.CopyN(io.Discard, in, int64(offset)-64); err != nil {
			return "", err
		}
		var sig [6]byte
		if _, err = io.ReadFull(in, sig[:]); err != nil || string(sig[:4]) != "PE\x00\x00" || binary.LittleEndian.Uint16(sig[4:]) != machine {
			return "", fmt.Errorf("unexpected PE target for %s", a.path())
		}
	} else if !matchesTarget(header, a.target) {
		return "", fmt.Errorf("unexpected executable platform for %s", a.path())
	}
	if _, err := io.Copy(hash, gz); err != nil {
		return "", err
	}
	raw := hex.EncodeToString(hash.Sum(nil))
	sum, err := a.checksum(key, raw)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(filepath.Dir(a.receipt()), 0755); err == nil {
		err = writeAtomic(a.receipt(), []byte(raw+" "+sum))
	}
	if err != nil {
		log.Printf("cannot cache %s: %v", a.path(), err)
	}
	return raw, nil
}

func matchesTarget(h [20]byte, target string) bool {
	le := binary.LittleEndian
	if target == "darwin_arm64" {
		return le.Uint32(h[:]) == macho.Magic64 && macho.Cpu(le.Uint32(h[4:])) == macho.CpuArm64
	}
	if string(h[:4]) != elf.ELFMAG || elf.Class(h[4]) != elf.ELFCLASS64 || elf.Data(h[5]) != elf.ELFDATA2LSB {
		return false
	}
	m := elf.Machine(le.Uint16(h[18:]))
	return target == "linux_arm64" && m == elf.EM_AARCH64 || target == "linux_amd64" && m == elf.EM_X86_64
}

func writeAtomic(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return replace(path, func(w io.Writer) error { _, err := w.Write(data); return err })
}

func replace(path string, write func(io.Writer) error) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".bundle-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = write(tmp)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
