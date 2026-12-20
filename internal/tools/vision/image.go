// Purpose: Decode bounded skill and file images and project native tool results.
// Pattern: Media result adapter.
// Usage: Local snapshot reads and the skill reader share a decoder allowance.
// Related: internal/tools/local/image.go, internal/tools/skilltool/read.go, internal/media/imagefile/decode.go.
package vision

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/keonho-kim/meca/internal/agent/media"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
)

func Skill(ctx context.Context, gate chan struct{}, file *skills.ResourceFile, path string) (toolapi.Result, error) {
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return toolapi.Result{}, ctx.Err()
	}
	body, err := file.ReadBytes(ctx, media.MaxBytes)
	if err != nil {
		return toolapi.Result{}, err
	}
	image, err := imagefile.Decode(ctx, path, body)
	if err != nil {
		return toolapi.Result{}, err
	}
	metadata, err := json.Marshal(instruction.ReferencePage{MediaType: image.MIME, Width: image.Width, Height: image.Height, Binary: true})
	return toolapi.Result{Images: []media.Image{image}, Content: metadata, Summary: "Skill image read"}, err
}

func Snapshot(ctx context.Context, path, display string, data []byte) (out toolapi.Result, err error) {
	image, err := imagefile.Decode(ctx, display, data)
	if err != nil {
		return out, err
	}
	// Unchanged transport bytes already have a digest. Rehash the source only
	// when a container/frame conversion produced different compressed bytes.
	sourceDigest := image.Digest
	if len(data) != len(image.Data) || &data[0] != &image.Data[0] {
		digest := sha256.Sum256(data)
		sourceDigest = fmt.Sprintf("%x", digest)
	}
	metadata := struct {
		Path, Format, MIME       string
		Width, Height, SizeBytes int
		Representative           bool
	}{image.Path, image.Format, image.MIME, image.Width, image.Height, len(image.Data), image.Representative}
	body, err := json.Marshal(metadata)
	if err != nil {
		return out, err
	}
	return toolapi.Result{Images: []media.Image{image}, Content: body, Summary: "Image loaded", Versions: map[string]string{path: sourceDigest}}, nil
}
