// Purpose: Resize owned context, reply and original-payload reservations without waiting.
// Pattern: A private balance per caller, charged to a category and the aggregate process ledger.
// Usage: Owners reserve before growth and close on every exit. Payloads share capacity with journal writers.
// Related: internal/processmemory/aggregate.go, internal/processmemory/transient.go.
package processmemory

import (
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const (
	ContextBytes int64 = 1 << 30
	ReplyBytes   int64 = 256 << 20
)

var (
	contexts = byteBudget{maximum: ContextBytes, working: true, limitError: fault.New(diag.ResourceExhausted, diag.ContextMemoryLimit)}
	replies  = byteBudget{maximum: ReplyBytes, working: true, limitError: fault.New(diag.ResourceExhausted, diag.ReplyMemoryLimit)}
)

// Working memory may not consume the reserve for completing pending writes.
// Never wait while retaining a partially built response or decoded payload.
type reservation struct {
	bytes  int64
	closed bool
}

func (b *byteBudget) resize(r *reservation, next int64) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.closed || next < 0 || next-r.bytes > b.maximum-b.used {
		return b.limitError
	}
	if next == r.bytes {
		return nil
	}
	delta := next - r.bytes
	if err := processBudget().resize(delta, b.working); err != nil {
		return err
	}
	b.used += delta
	r.bytes = next
	if delta < 0 {
		b.wake()
	}
	return nil
}

func (b *byteBudget) close(r *reservation) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !r.closed && r.bytes != 0 {
		b.used -= r.bytes
		_ = processBudget().resize(-r.bytes, b.working)
		r.bytes = 0
		b.wake()
	}
	r.closed = true
}

// Keep category-specific handles to prevent releasing a reply against the
// context pool and to accept the native size type of payload readers.
type ContextLease struct{ balance reservation }
type ReplyLease struct{ balance reservation }
type PayloadLease struct{ balance reservation }

func NewContextLease() *ContextLease { return &ContextLease{} }
func NewReplyLease() *ReplyLease     { return &ReplyLease{} }
func NewPayloadLease() *PayloadLease { return &PayloadLease{} }

func (l *ContextLease) Resize(n int64) error { return contexts.resize(&l.balance, n) }
func (l *ReplyLease) Resize(n int64) error   { return replies.resize(&l.balance, n) }
func (l *PayloadLease) Resize(n int) error   { return payloads.resize(&l.balance, int64(n)) }

func (l *ContextLease) Close() { contexts.close(&l.balance) }
func (l *ReplyLease) Close()   { replies.close(&l.balance) }
func (l *PayloadLease) Close() { payloads.close(&l.balance) }
