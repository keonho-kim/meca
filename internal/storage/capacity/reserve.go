// Purpose: Bound durable allocations while preserving all existing user records and backups.
// Pattern: Process-shared reservation counter with explicit publication ownership.
// Usage: Session, request and encryption-key stores reserve before publishing new persistent state.
// Related: internal/config/statefs/lock.go, internal/storage/serverrequests/capacity.go.
package capacity

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/config/statefs"
	"github.com/keonho-kim/meca/internal/diagnostics"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/filemeta"
)

var ErrLimit = faults.Errorf(diagcatalog.CapacityStorageCapacityLimitReachedExistingRecordsAnd)

// Reserve commits the slot before its side effect. Uncertain or interrupted
// publication keeps the slot, so retries cannot silently exceed the ceiling.
func Reserve(ctx context.Context, directory string, maximum int64, initial func() (int64, error)) (reservation *Reservation, resultErr error) {
	if maximum < 1 {
		return nil, faults.Errorf(diagcatalog.CapacityInvalidStorageAllocationLimit)
	}
	locked, err := statefs.OpenLocked(ctx, directory)
	if err != nil {
		return nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, locked.Close()) }()
	count, err := readCount(locked.Root)
	if errors.Is(err, os.ErrNotExist) {
		count, err = initial()
	}
	if err != nil {
		return nil, err
	}
	if count < 0 || count >= maximum {
		diagnostics.Log(ctx, diagcatalog.StorageCapacityLow, "component", "storage", "count", count, "limit", maximum, "status", "full")
		return nil, ErrLimit
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := CheckFree(directory, 1<<30); err != nil {
		return nil, err
	}
	if err := writeCount(locked.Root, count+1); err != nil {
		return nil, err
	}
	if count+1 >= maximum-maximum/10 {
		diagnostics.Log(ctx, diagcatalog.StorageCapacityLow, "component", "storage", "count", count+1, "limit", maximum, "status", "near_limit")
	}
	return &Reservation{directory: directory}, nil
}

func readCount(root *os.Root) (count int64, resultErr error) {
	info, err := root.Lstat("allocated")
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() || !filemeta.Private(filepath.Join(root.Name(), "allocated"), info) || info.Size() > 32 {
		return 0, faults.Errorf(diagcatalog.CapacityInvalidPrivateAllocationCounterContentsPreserved)
	}
	file, current, err := filemeta.Inspect(root.Open("allocated"))
	if err != nil {
		return 0, err
	}
	defer func() { resultErr = errors.Join(resultErr, file.Close()) }()
	if !os.SameFile(info, current) {
		return 0, faults.Errorf(diagcatalog.CapacityAllocationCounterChangedWhileOpening)
	}
	body, err := io.ReadAll(io.LimitReader(file, 33))
	if err != nil {
		return 0, err
	}
	parts := strings.Split(string(body), "\n")
	if len(body) > 32 || len(parts) != 3 || parts[0] != "v1" || parts[2] != "" {
		return 0, faults.Errorf(diagcatalog.CapacityUnsupportedAllocationCounterContentsPreserved)
	}
	count, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || count < 0 {
		return 0, faults.Errorf(diagcatalog.CapacityInvalidAllocationCountContentsPreserved)
	}
	return count, nil
}

func writeCount(root *os.Root, count int64) error {
	return statefs.Replace(root, "allocated", []byte("v1\n"+strconv.FormatInt(count, 10)+"\n"))
}
