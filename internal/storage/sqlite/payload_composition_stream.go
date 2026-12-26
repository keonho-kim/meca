// Purpose: Stream composed large text from verified same-database leaf payloads.
// Pattern: Lazy single-level payload reader.
// Usage: Original document views use codec-5 references without restoring a complete original.
// Related: internal/storage/sqlite/payload_composition_read.go, internal/storage/content/stream_text.go.
package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"hash"
	"io"
	"strconv"

	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/storage/content"
)

type composedPayloadSource struct {
	store        *Store
	id           string
	size, stored int
	digest       []byte
}

type composedPayloadReader struct {
	ctx                      context.Context
	store                    *Store
	parts                    []payloadPart
	index                    int
	literal                  []byte
	leaf                     io.Reader
	leafClose                func() error
	leafHash                 hash.Hash
	leafDigest               []byte
	leafSize, leafRead       int
	manifestLease, leafLease *processmemory.PayloadLease
}

func (m *composedPayloadSource) openComposition(ctx context.Context) (*composedPayloadReader, error) {
	manifestLease := processmemory.NewPayloadLease()
	if err := manifestLease.Resize(3*m.stored + 1<<20); err != nil {
		manifestLease.Close()
		return nil, err
	}
	var body []byte
	err := m.store.db.QueryRowContext(ctx, `SELECT body FROM payloads WHERE id=? AND codec=? AND raw_bytes=? AND digest=?`,
		m.id, composedPayloadCodec, m.size, m.digest).Scan(&body)
	if err != nil {
		manifestLease.Close()
		return nil, err
	}
	if len(body) != m.stored {
		manifestLease.Close()
		return nil, fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	decoder := json.NewDecoder(bytes.NewBuffer(body))
	decoder.DisallowUnknownFields()
	var parts []payloadPart
	if err := decoder.Decode(&parts); err != nil {
		manifestLease.Close()
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF || len(parts) == 0 || len(parts) > 2*maxCompositionReferences+1 {
		manifestLease.Close()
		return nil, fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	for _, part := range parts {
		if (part.Reference > 0) == (len(part.Literal) > 0) || part.Reference < 0 {
			manifestLease.Close()
			return nil, fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
		}
	}
	return &composedPayloadReader{ctx: ctx, store: m.store, parts: parts, manifestLease: manifestLease,
		leafLease: processmemory.NewPayloadLease()}, nil
}

func (r *composedPayloadReader) Read(output []byte) (int, error) {
	if len(output) == 0 {
		return 0, nil
	}
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		if len(r.literal) > 0 {
			n := copy(output, r.literal)
			r.literal = r.literal[n:]
			return n, nil
		}
		if r.leaf != nil {
			n, err := r.leaf.Read(output)
			if n > 0 {
				r.leafRead += n
				if r.leafRead > r.leafSize {
					return 0, fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
				}
				_, _ = r.leafHash.Write(output[:n])
			}
			if err == io.EOF {
				if r.leafRead != r.leafSize || !bytes.Equal(r.leafHash.Sum(nil), r.leafDigest) {
					return 0, fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
				}
				if closeErr := r.closeLeaf(); closeErr != nil {
					return 0, closeErr
				}
				if n > 0 {
					return n, nil
				}
				continue
			}
			return n, err
		}
		if r.index == len(r.parts) {
			return 0, io.EOF
		}
		part := r.parts[r.index]
		r.index++
		if len(part.Literal) > 0 {
			r.literal = part.Literal
			continue
		}
		if err := r.openLeaf(part.Reference); err != nil {
			return 0, err
		}
	}
}

func (r *composedPayloadReader) openLeaf(id int64) error {
	var codec, size, stored int
	var digest []byte
	err := r.store.db.QueryRowContext(r.ctx, `SELECT codec,raw_bytes,length(body),digest FROM payloads WHERE id=?`, id).
		Scan(&codec, &size, &stored, &digest)
	if err != nil {
		return err
	}
	if codec < 0 || codec > 2 && codec != blockedPayloadCodec || size < 1 || size > content.MaxBytes || stored < 1 || stored > size || len(digest) != sha256.Size {
		return fault.New(diag.IntegrityFailed, diag.ContentStoredPayloadIntegrityCheckFailed)
	}
	var source io.Reader = &payloadChunks{ctx: r.ctx, store: r.store, id: strconv.FormatInt(id, 10), size: stored}
	reserve := r.leafLease.Resize
	if codec == blockedPayloadCodec {
		payload, err := r.store.blockMetadata(r.ctx, strconv.FormatInt(id, 10), r.leafLease.Resize)
		if err != nil {
			return err
		}
		source, codec = &blockReader{payload: payload, ctx: r.ctx}, 0
		base := 3*stored + 10*content.BlockBytes
		reserve = func(bytes int) error { return r.leafLease.Resize(base + bytes) }
	}
	decoded, closeDecoded, err := content.OpenDecodedPayload(codec, size, source, reserve)
	if err != nil {
		return err
	}
	r.leaf, r.leafClose = decoded, closeDecoded
	r.leafSize, r.leafRead = size, 0
	r.leafDigest, r.leafHash = digest, sha256.New()
	return nil
}

func (r *composedPayloadReader) closeLeaf() error {
	if r.leafClose == nil {
		return nil
	}
	err := r.leafClose()
	r.leaf, r.leafClose = nil, nil
	r.leafHash, r.leafDigest = nil, nil
	r.leafLease.Close()
	r.leafLease = processmemory.NewPayloadLease()
	return err
}

func (r *composedPayloadReader) Close() error {
	err := r.closeLeaf()
	r.manifestLease.Close()
	r.leafLease.Close()
	return err
}
