// Purpose: Attach immutable local image bytes using each provider's documented request dialect.
// Pattern: Multimodal request adapter.
// Usage: Messages flushes tool images after their complete native result group.
// Related: internal/provider/protocol/tools.go, internal/provider/protocol/response_input.go.
package protocol

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/keonho-kim/meca/internal/agent/media"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/media/thumbnail"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/protocol/native"
)

func attachImages(ctx context.Context, kind connection.ProviderKind, message *Message, images []media.Image, origin string) error {
	if len(images) == 0 {
		return nil
	}
	if message.Role != "user" {
		return faults.Errorf(diagcatalog.ProtocolProviderImageInputsRequireAUserMessage)
	}
	text, ok := message.Content.(string)
	if !ok && message.Content != nil {
		return faults.Errorf(diagcatalog.ProtocolImageInputsRequireAnUnencodedTextMessage)
	}
	var parts []native.ContentPart
	if kind != connection.Ollama {
		parts = make([]native.ContentPart, 0, 1+2*len(images))
		if text != "" {
			parts = append(parts, native.ContentPart{Type: "text", Text: text})
		}
	}
	for i, source := range images {
		image, err := thumbnail.ForModel(ctx, source)
		if err != nil {
			return err
		}
		label := fmt.Sprintf("%s %d: %s (%dx%d)", origin, i+1, source.Path, image.Width, image.Height)
		if source.Width != image.Width || source.Height != image.Height {
			label += fmt.Sprintf(" from %dx%d", source.Width, source.Height)
		}
		prefix := ""
		if kind != connection.Ollama {
			prefix = "data:" + image.MIME + ";base64,"
		}
		encoded, err := encodeImage(image.Data, prefix)
		if err != nil {
			return err
		}
		if kind == connection.Ollama {
			message.Images = append(message.Images, encoded)
			text = strings.TrimSpace(text + "\n" + label)
		} else {
			parts = append(parts, native.ContentPart{Type: "text", Text: label}, native.ContentPart{Type: "image_url", ImageURL: &native.ImageURL{URL: encoded}})
		}
	}
	message.Content = text
	if kind != connection.Ollama {
		message.Content = parts
	}
	return nil
}

// The builder owns one final-size allocation; the encoder writes directly into
// it instead of allocating separate encoded bytes, a string and a data URL.
func encodeImage(data []byte, prefix string) (string, error) {
	var out strings.Builder
	out.Grow(len(prefix) + base64.StdEncoding.EncodedLen(len(data)))
	out.WriteString(prefix)
	encoder := base64.NewEncoder(base64.StdEncoding, &out)
	if _, err := encoder.Write(data); err != nil {
		return "", err
	}
	if err := encoder.Close(); err != nil {
		return "", err
	}
	return out.String(), nil
}

func responseContent(message Message) any {
	parts, _ := message.Content.([]native.ContentPart)
	if len(parts) == 0 {
		return message.Content
	}
	content := make([]map[string]any, 0, len(parts))
	for _, part := range parts {
		if part.ImageURL != nil {
			content = append(content, map[string]any{"type": "input_image", "image_url": part.ImageURL.URL})
		} else {
			content = append(content, map[string]any{"type": "input_text", "text": part.Text})
		}
	}
	return content
}
