//go:build !windows && !linux && !darwin

// Purpose: Report unavailable resident-memory measurement on unsupported operating systems.
// Pattern: Explicit platform boundary.
// Usage: Terminal status presents an unavailable value when native measurement is absent.
// Related: internal/processmemory/resident_linux.go, internal/processmemory/resident_darwin.go.
package processmemory

import (
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func residentBytes(int) (uint64, error) {
	return 0, faults.Errorf(diagcatalog.ProcessmemoryResidentMemoryMeasurementIsUnavailableOnThis)
}

func searchBytes(int, func(string) bool) uint64 { return 0 }
