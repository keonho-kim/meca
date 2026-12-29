// Purpose: Measure remaining context admission without exposing internal ledgers to callers.
// Pattern: Test fixture probing the actual configured process and category limits.
// Usage: Isolated tests reserve the remaining allowance to verify fallback and release.
// Related: internal/processmemory/lease.go, internal/processmemory/aggregate.go.
package memorytest

import "github.com/keonho-kim/meca/internal/processmemory"

func AvailableContext() int64 {
	lease := processmemory.NewContextLease()
	defer lease.Close()
	var low int64
	high := processmemory.ContextBytes
	for low < high {
		mid := low + (high-low+1)/2
		if lease.Resize(mid) == nil {
			low = mid
		} else {
			high = mid - 1
		}
	}
	return low
}
