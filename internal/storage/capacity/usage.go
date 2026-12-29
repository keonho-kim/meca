// Purpose: Read conservative persistent allocation usage under the counter's process-shared lock.
// Pattern: Read-only capacity query.
// Usage: Server capability discovery reports quota pressure before admission fails.
// Related: internal/storage/capacity/reserve.go, internal/storage/serverrequests/page.go.
package capacity

import (
	"context"
	"errors"
	"os"

	"github.com/keonho-kim/meca/internal/config/statefs"
)

func Allocated(ctx context.Context, directory string) (count int64, resultErr error) {
	locked, err := statefs.OpenLocked(ctx, directory)
	if err != nil {
		return 0, err
	}
	defer func() { resultErr = errors.Join(resultErr, locked.Close()) }()
	count, err = readCount(locked.Root)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	return count, err
}
