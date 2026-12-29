// Purpose: Derive multimodal input identities for durable deduplication.
// Pattern: Pure request identity function.
// Usage: The admission store and server Start share this identity contract.
// Related: internal/storage/serverrequests/ledger.go, internal/commands/server/tasks.go.
package server

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"hash"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/host"
)

func validRequestKey(key string) bool {
	return len(key) >= 8 && len(key) <= 128 && utf8.ValidString(key) && !strings.ContainsAny(key, "\r\n\x00")
}

// The two durable formats use different count encodings. Preserve their
// domains and ordering while sharing length framing and a bounded scratch area.
type inputHash struct {
	hash.Hash
	buf [4096]byte
}

func (h *inputHash) number(n int) {
	binary.BigEndian.PutUint64(h.buf[:8], uint64(n))
	h.Write(h.buf[:8])
}

func (h *inputHash) field(value string) {
	h.number(len(value))
	for len(value) > 0 {
		n := copy(h.buf[:], value)
		h.Write(h.buf[:n])
		value = value[n:]
	}
}

func (h *inputHash) digest() (out [sha256.Size]byte) {
	h.Sum(out[:0])
	return out
}

func InputDigest(text string, images []media.Image) [32]byte {
	h := inputHash{Hash: sha256.New()}
	h.field("meca-task-input-v1")
	h.field(text)
	h.number(len(images))
	for _, i := range images {
		h.field(i.Digest)
		h.field(i.MIME)
	}
	return h.digest()
}

func attachmentDigest(ctx context.Context, text string, ids, paths []string) ([32]byte, error) {
	h := inputHash{Hash: sha256.New()}
	h.field("native-attachments-v1")
	if data := host.Request(ctx); data != nil {
		body, err := json.Marshal(data)
		if err != nil {
			return [32]byte{}, err
		}
		h.field("host-context-v1")
		h.number(len(body))
		h.Write(body)
	}
	h.field(text)
	for _, values := range [][]string{ids, paths} {
		h.field(strconv.Itoa(len(values)))
		for _, value := range values {
			h.field(value)
		}
	}
	return h.digest(), nil
}
