// Purpose: Own bounded public-channel history shared by receivers within one request lifetime.
// Pattern: Mutex-owned contiguous log window with repository fallback.
// Usage: Publication appends committed values; inbox and explicit history reads use read.
// Related: internal/agent/team/inbox.go, internal/agent/team/publication.go.
package channel

import (
	"sort"
	"sync"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
)

const (
	historyBytes   = 2 * 1024 * 1024
	historyEntries = 128
)

type Entry struct {
	Message Message
	Context modelapi.Message // Automatic context only. Explicit chat reads use Message.Text.
}

func (v Entry) retainedBytes() int {
	return v.Message.contextTextBytes() + 512 + v.Message.metadataBytes()
}

func (m Message) metadataBytes() int {
	size := len(m.Omit) * 32
	if m.Notice != nil {
		size += 32
	}
	if note := m.Note; note != nil {
		for _, name := range note.Mentions {
			size += len(name) + 16
		}
		if work := note.Work; work != nil {
			size += len(work.Contract)
			for _, path := range work.Paths {
				size += len(path) + 16
			}
			for _, domain := range work.Domains {
				size += len(domain.Domain) + 24
			}
		}
	}
	for _, image := range m.Images {
		size += cap(image.Data) + len(image.Path) + len(image.MIME) + len(image.Format) + len(image.Digest) + 128
	}
	return size
}

type History struct {
	mu             sync.Mutex
	loading        *historyLoad[Entry]
	selecting      *historyLoad[Message]
	values         []Entry
	head, count    int
	after, through int64
	bytes          int
}

// The ring grows only as slots are used. A large evicted entry is zeroed
// immediately. Binary search accommodates gaps in public timeline numbers.
func (h *History) entry(i int) *Entry {
	return &h.values[(h.head+i)%historyEntries]
}

func (h *History) search(sequence int64) int {
	return sort.Search(h.count, func(i int) bool { return h.entry(i).Message.Sequence >= sequence })
}

// Metadata borrows only immutable identity and sizing facts from the current window.
func (h *History) Metadata(sequence int64) (Metadata, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := h.search(sequence)
	if i == h.count || h.entry(i).Message.Sequence != sequence {
		return Metadata{}, false
	}
	m := &h.entry(i).Message
	meta := Metadata{Sequence: sequence, From: m.From, Kind: m.Kind(), Bytes: m.ContextBytes()}
	if m.Note != nil {
		meta.Forward = m.Note.Forward
	}
	return meta, true
}

func observePublic(message Message) Entry {
	if message.Discussion {
		return Entry{Message: message}
	}
	value := message.Context()
	// Peer attribution and raw text share one immutable string allocation.
	boundary := len(value.Content) - len(message.Text)
	prefix := value.Content[:boundary]
	message.Prefix = &prefix
	message.Text = value.Content[boundary:]
	return Entry{message, value}
}

func (h *History) Append(message Message, previous int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if previous == 0 {
		previous = message.Sequence - 1
	}
	if h.through != previous {
		h.reset(previous)
	}
	// Cache admission precedes the potentially large attribution allocation.
	if message.contextTextBytes()+message.metadataBytes() > historyBytes {
		h.reset(message.Sequence)
		h.values = nil
		return
	}
	h.add(observePublic(message))
}

// AppendNotices borrows immutable addresses through the first non-chat item.
// Misses and gaps leave the cursor for the ordinary journal reader.
func (h *History) AppendNotices(after, through int64, member string, dst []*Notice) ([]*Notice, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if after < h.after || after >= h.through || after >= through {
		return dst, after
	}
	for i := h.search(after + 1); i < h.count; i++ {
		m := &h.entry(i).Message
		if m.Sequence > through || !m.Discussion || m.Notice == nil {
			break
		}
		if m.Attention(member) {
			dst = append(dst, m.Notice)
		}
		after = m.Sequence
	}
	return dst, after
}

// cached requires mu. Filtered reads do not describe a contiguous interval.
func (h *History) cached(after, through int64, budget PageBudget) ([]Entry, bool) {
	if through == 0 || budget.Index || budget.Thread != 0 || after < h.after || after >= h.through {
		return nil, false
	}
	first := h.search(after + 1)
	if first >= h.count {
		return nil, false
	}
	end, used := first, 0
	for end < h.count {
		m := &h.entry(end).Message
		if m.Sequence > through {
			break
		}
		cost := m.ContextBytes()
		if budget.Notices && m.Discussion {
			cost -= len(m.Text)
		}
		if !budget.Fits(end-first, used, cost) {
			break
		}
		used += cost
		end++
	}
	page := make([]Entry, end-first)
	n := copy(page, h.values[(h.head+first)%historyEntries:])
	copy(page[n:], h.values)
	if budget.Notices {
		for i := range page {
			if page[i].Message.Discussion {
				page[i].Message.Text = ""
			}
		}
	}
	return page, true
}

func (h *History) reset(after int64) {
	clear(h.values)
	h.values = h.values[:0]
	h.head, h.count = 0, 0
	h.after, h.through, h.bytes = after, after, 0
}

func (h *History) add(value Entry) {
	cost := value.retainedBytes()
	if cost > historyBytes {
		h.reset(value.Message.Sequence)
		h.values = nil
		return
	}
	for h.count > 0 && (h.bytes+cost > historyBytes || h.count >= historyEntries) {
		oldest := h.entry(0)
		h.after = oldest.Message.Sequence
		h.bytes -= oldest.retainedBytes()
		*oldest = Entry{}
		h.head = (h.head + 1) % historyEntries
		h.count--
	}
	// If only one large entry fits, keep reusing its slot.
	if h.count == 0 {
		h.head = 0
		h.values = h.values[:0]
	}
	if slot := (h.head + h.count) % historyEntries; slot == len(h.values) {
		h.values = append(h.values, value)
	} else {
		h.values[slot] = value
	}
	h.count++
	h.through = value.Message.Sequence
	h.bytes += cost
}
