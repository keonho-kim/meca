//go:build tsbundledeps

// Purpose: Keep the isolated compiler's module versions and checksums in devtools.
// Pattern: Build-only dependency declarations, excluded from the generator binary.
// Usage: go mod tidy tracks these imports even though the worker builds in a temporary module.
// Related: devtools/cmd/tsbundle/main.go, devtools/go.mod.
package main

import (
	_ "github.com/zeebo/xxh3"
	_ "golang.org/x/sync/errgroup"
	_ "golang.org/x/sys/cpu"
	_ "golang.org/x/text/unicode/norm"
	_ "google.golang.org/protobuf/proto"
)
