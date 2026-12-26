// Purpose: Bind one-based image selections to immutable user attachment identities.
// Pattern: Request-local sharing with journal recovery for queued assignments.
// Usage: Only the parent can translate a current attachment number into a digest.
// Related: internal/storage/sqlite/history_image.go, internal/commands/teamrequest/delegation.go.
package teamrequest

import (
	"context"
	"strconv"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func imageIndex(ref string, n int) int {
	text, ok := strings.CutPrefix(ref, "image:")
	if !ok {
		return -1
	}
	i, err := strconv.Atoi(text)
	if err != nil || i < 1 || i > n {
		return -2
	}
	return i - 1
}

func (c *coordinator) attachments(ctx context.Context, t *assignment) ([]media.Image, error) {
	var images []media.Image
	var refs []string
	for _, ref := range t.Share {
		digest, ok := strings.CutPrefix(ref, "image:")
		if !ok {
			refs = append(refs, ref)
			continue
		}
		var image media.Image
		for _, item := range c.base.Images {
			if item.Digest == digest {
				image = item
				break
			}
		}
		if image.Digest == "" {
			store, ok := c.reader.(interface {
				UserImage(context.Context, string) (media.Image, error)
			})
			if !ok {
				return nil, fault.Errorf(diag.ServerImageMissing)
			}
			var err error
			image, err = store.UserImage(ctx, digest)
			if err != nil {
				return nil, err
			}
		}
		images = append(images, image)
	}
	t.Share = refs
	return images, media.CheckInput(images)
}
