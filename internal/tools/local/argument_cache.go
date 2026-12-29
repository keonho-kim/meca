// Purpose: Reuse immutable parsed call arguments across planning and preparation within one dispatch.
// Pattern: Executor-owned bounded per-call cache.
// Usage: Local planning and preparation call parsedCall; lifecycle boundaries clear retained arguments.
// Related: internal/tools/local/parallel.go, internal/tools/local/prepare.go, internal/tools/local/catalog/arguments.go.
package local

import (
	"bytes"
	"sync"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	toolcatalog "github.com/keonho-kim/meca/internal/tools/local/catalog"
	"golang.org/x/sync/semaphore"
)

const argumentCacheBytes = 8 << 20

// Optional parsed inputs share one process allowance. A miss never waits.
var argumentSpace = semaphore.NewWeighted(2 * argumentCacheBytes)

type argumentKey struct {
	name string
	id   string
}
type parsedArguments struct {
	outputs *shellOutput
	raw     []byte
	spec    toolcatalog.Specification
	input   toolcatalog.Arguments
	bytes   int
}
type argumentCache struct {
	mu         sync.Mutex
	values     map[argumentKey]parsedArguments
	bytes      int
	generation uint64
}

func (c *argumentCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values = nil
	if c.bytes > 0 {
		argumentSpace.Release(int64(c.bytes))
	}
	c.bytes = 0
	c.generation++
}

func (e *Executor) parsedCall(call toolapi.Call) (toolcatalog.Specification, toolcatalog.Arguments, error) {
	parsed, err := e.cachedArguments(call)
	return parsed.spec, parsed.input, err
}

// ValidateCallArguments shares local parsing with planning and preparation.
func (e *Executor) ValidateCallArguments(call toolapi.Call, definition toolapi.Definition) error {
	if call.Name == definition.Name && toolcatalog.MatchesParameters(definition) {
		if argumentWeight(call) > argumentCacheBytes {
			_, _, err := toolcatalog.Parse(call)
			return err
		}
		_, err := e.cachedArguments(call)
		return err
	}
	_, err := toolapi.ValidateArguments(definition, call.Arguments)
	return err
}

func argumentWeight(call toolapi.Call) int {
	return 2*len(call.Arguments) + 512
}

func (e *Executor) cachedArguments(call toolapi.Call) (parsedArguments, error) {
	if err := call.CheckIdentity(); err != nil {
		return parsedArguments{}, err
	}
	key := argumentKey{call.Name, call.ID}
	cache := &e.arguments
	cache.mu.Lock()
	known, ok := cache.values[key]
	generation := cache.generation
	cache.mu.Unlock()
	if ok && bytes.Equal(known.raw, call.Arguments) {
		return known, nil
	}
	spec, input, err := toolcatalog.Parse(call)
	parsed := parsedArguments{spec: spec, input: input, bytes: argumentWeight(call)}
	if err != nil {
		return parsed, err
	}
	size := parsed.bytes
	if size > argumentCacheBytes {
		return parsed, nil
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if _, exists := cache.values[key]; exists || cache.generation != generation || size > argumentCacheBytes-cache.bytes || !argumentSpace.TryAcquire(int64(size)) {
		return parsed, nil
	}
	if cache.values == nil {
		cache.values = make(map[argumentKey]parsedArguments)
	}
	// Provider IDs may repeat, and a caller can edit its buffer in place.
	parsed.raw = bytes.Clone(call.Arguments)
	cache.values[key] = parsed
	cache.bytes += size
	return parsed, nil
}

// ReleaseArguments drops all validated calls once the dispatch workers have joined.
func (e *Executor) ReleaseArguments() { e.arguments.clear() }

// Reuse only the exact validated call and charge its paths to the existing allowance.
func (c *argumentCache) rememberOutputs(call toolapi.Call, result shellOutput) {
	size := 64 + cap(result.Paths)*16
	for _, name := range result.Paths {
		size += len(name)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := argumentKey{call.Name, call.ID}
	known, ok := c.values[key]
	if !ok || known.outputs != nil || !bytes.Equal(known.raw, call.Arguments) || size > argumentCacheBytes-c.bytes || !argumentSpace.TryAcquire(int64(size)) {
		return
	}
	c.bytes += size
	known.outputs = &result
	c.values[key] = known
}
