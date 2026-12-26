// Purpose: Verify block reads preserve exact originals, Unicode positions and selected-block integrity.
// Pattern: Content format behavior tests.
// Usage: go test ./internal/storage/content -run TestBlock.
// Related: internal/storage/content/block_encode.go, internal/storage/content/block_read.go.
package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestBlockRoundTripsRawAndDecodedText(t *testing.T) {
	for _, raw := range []string{
		`{"data":"` + strings.Repeat("x", 2*BlockBytes) + `"}`,
		`"  ` + strings.Repeat("x", BlockBytes-5) + `\ud83d\ude00\n` + strings.Repeat("한", BlockBytes) + `  "`,
		`"` + strings.Repeat(`\\\"\u1234`, BlockBytes/3) + `"`,
		`"\ud800\n` + strings.Repeat("plain", BlockBytes/2) + `\udc00\t끝"`,
	} {
		t.Run(raw[:min(len(raw), 12)], func(t *testing.T) {
			var codec Codec
			t.Cleanup(func() { _ = codec.Close() })
			digest := sha256.Sum256([]byte(raw))
			index, blocks, err := codec.EncodeBlocks([]byte(raw), digest[:])
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := ParseBlockIndex(index.Marshal(), len(raw), index.Digest[:])
			if err != nil {
				t.Fatal(err)
			}
			load := func(i int) ([]byte, error) {
				b := parsed.Blocks[i]
				return codec.DecodeVerified(b.Codec, b.RawBytes, b.ID(), blocks[i])
			}
			for _, rawView := range []bool{true, false} {
				want := raw
				if !rawView && index.String {
					if err := json.Unmarshal([]byte(raw), &want); err != nil {
						t.Fatal(err)
					}
				}
				var stream bytes.Buffer
				err := parsed.Stream(rawView, load, func(part []byte) error {
					_, err := stream.Write(part)
					return err
				})
				if err != nil || stream.String() != want {
					t.Fatalf("stream raw=%v length=%d: %v", rawView, stream.Len(), err)
				}
				for _, offset := range []int{0, BlockBytes - 9, BlockBytes + 3, len(want) - 4} {
					if offset < 0 || offset >= len(want) {
						continue
					}
					out := make([]byte, min(128, len(want)-offset))
					if n, err := parsed.ReadAt(out, int64(offset), rawView, load); err != nil || n != len(out) || string(out) != want[offset:offset+len(out)] {
						t.Fatalf("raw=%v offset=%d n=%d err=%v", rawView, offset, n, err)
					}
				}
				out := make([]byte, len(want)+1)
				n, err := parsed.ReadAt(out, 0, rawView, load)
				if err != io.EOF || n != len(want) || string(out[:n]) != want {
					t.Fatalf("full read: n=%d: %v", n, err)
				}
			}
		})
	}
}

func TestBlockRejectsMalformedEscapesAfterValidText(t *testing.T) {
	var codec Codec
	defer codec.Close()
	for _, suffix := range []string{`\q`, `\u123`, "\t", `"tail`} {
		raw := []byte(`"` + strings.Repeat(`\n`, BlockBytes/2) + suffix + `"`)
		digest := sha256.Sum256(raw)
		if _, _, err := codec.EncodeBlocks(raw, digest[:]); err == nil {
			t.Fatalf("accepted malformed suffix %q", suffix)
		}
	}
}

func TestBlockIndexRejectsCorruptionAndWrongSource(t *testing.T) {
	var codec Codec
	defer codec.Close()
	raw := []byte(`"` + strings.Repeat("x", BlockBytes*2) + `"`)
	digest := sha256.Sum256(raw)
	index, _, err := codec.EncodeBlocks(raw, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	body := index.Marshal()
	wrong := sha256.Sum256([]byte("wrong"))
	if _, err := ParseBlockIndex(body, index.RawBytes, wrong[:]); err == nil {
		t.Fatal("wrong original accepted")
	}
	for _, at := range []int{0, 8, 20, 90, len(body) - 1} {
		changed := bytes.Clone(body)
		changed[at] ^= 1
		if _, err := ParseBlockIndex(changed, index.RawBytes, index.Digest[:]); err == nil {
			t.Fatal("corrupt index accepted", at)
		}
	}
}

func (c *Codec) EncodeBlocks(raw, digest []byte) (BlockIndex, [][]byte, error) {
	var blocks [][]byte
	index, err := c.WriteBlocks(context.Background(), bytes.NewReader(raw), len(raw), digest, func(_ int, body []byte) error { blocks = append(blocks, body); return nil })
	return index, blocks, err
}
