// Purpose: Reuse verified embedded runtimes and generate only missing targets.
// Pattern: Build plan shared by CI, installation and local checks.
// Usage: go -C devtools run ./cmd/tsbundle [-all] [-keys] [-target os_arch]
// Related: devtools/cmd/tsbundle/compiler.go, devtools/cmd/tsbundle/cache.go.
package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"slices"
	"strings"
	"time"
)

func main() {
	all := flag.Bool("all", false, "build every distribution target")
	target := flag.String("target", runtime.GOOS+"_"+runtime.GOARCH, "build one target")
	keys := flag.Bool("keys", false, "print the two cache keys without building")
	flag.Parse()
	list := []string{*target}
	if *all {
		list = nil
		for name := range targets {
			list = append(list, name)
		}
		slices.Sort(list)
	}
	if err := generate(list, *keys); err != nil {
		log.Fatal(err)
	}
}

func generate(list []string, keysOnly bool) error {
	for _, target := range list {
		if _, ok := targets[target]; !ok {
			if _, ok := windowsTargets[target]; !ok {
				return fmt.Errorf("unsupported target %q", target)
			}
		}
	}
	for _, group := range []string{"native", "compiler"} {
		start := time.Now()
		key, err := fingerprint(group)
		if err != nil {
			return err
		}
		if keysOnly {
			fmt.Printf("%s=%s-%s-%s\n", group, group, strings.Join(list, "-"), key)
			continue
		}
		var missing []asset
		var batches [][]asset
		digests := map[asset]string{}
		for _, target := range list {
			batch := []asset{compilerFile(target)}
			if group == "native" {
				batch = nativeFiles(target)
			}
			batches = append(batches, batch)
			for _, a := range batch {
				if raw := a.cached(key); raw != "" {
					digests[a] = raw
				} else {
					missing = append(missing, a)
				}
			}
		}
		if len(missing) > 0 && group == "compiler" {
			if err := compile(missing); err != nil {
				return err
			}
		}
		for _, a := range missing {
			if group == "native" {
				if err := fetch(a); err != nil {
					return err
				}
			}
			raw, err := a.record(key)
			if err != nil {
				return err
			}
			digests[a] = raw
		}
		for _, batch := range batches {
			if err := bindings(batch, digests); err != nil {
				return err
			}
		}
		fmt.Printf("%s: reused %d/%d, built %d in %s\n", group, len(digests)-len(missing), len(digests), len(missing), time.Since(start).Round(time.Millisecond))
	}
	return nil
}
