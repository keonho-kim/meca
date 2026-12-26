// Purpose: Fingerprint Claude's normalized earlier conversation without reserializing every prefix.
// Pattern: Request-owned incremental digest over unambiguous role and block boundaries.
// Usage: The request builder checks each continuation before appending its current blocks.
// Related: internal/provider/protocol/claude_request.go, internal/provider/protocol/claude/continuation.go.
package claude

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash"
)

type Prefix struct {
	digest hash.Hash
	role   string
	frame  [9]byte
}

// NewPrefix consumes the canonical encoding of the tool declarations in the request.
func NewPrefix(system string, tools json.RawMessage) *Prefix {
	if len(tools) == 0 {
		tools = json.RawMessage("null")
	}
	p := &Prefix{digest: sha256.New()}
	_, _ = p.digest.Write([]byte("meca-claude-prefix-v1\x00"))
	p.part(1, []byte(system))
	p.part(2, tools)
	return p
}

func (p *Prefix) part(kind byte, body []byte) {
	p.frame[0] = kind
	binary.LittleEndian.PutUint64(p.frame[1:], uint64(len(body)))
	_, _ = p.digest.Write(p.frame[:])
	_, _ = p.digest.Write(body)
}

func (p *Prefix) Append(role string, blocks []Block) error {
	for _, block := range blocks {
		if _, err := p.AppendBlock(role, block); err != nil {
			return err
		}
	}
	return nil
}

// AppendBlock consumes one canonical block, returning its bytes for wire replay.
// Block.MarshalJSON always delegates to json.Marshal, including extra fields.
func (p *Prefix) AppendBlock(role string, block Block) ([]byte, error) {
	body, err := block.MarshalJSON()
	if err != nil {
		return nil, err
	}
	if role != p.role {
		p.part(3, []byte(role))
		p.role = role
	}
	p.part(4, body)
	return body, nil
}

func (p *Prefix) Value() string { return hex.EncodeToString(p.digest.Sum(nil)) }
