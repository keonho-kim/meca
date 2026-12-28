// Purpose: Check image admission for user submissions and grouped tool results.
// Pattern: Request boundary regression tests.
// Usage: go test ./internal/agent/run -run TestSubmittedImages.
// Related: internal/agent/run/start.go, internal/agent/run/conversation.go.
package run

import (
	"errors"
	"fmt"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/tool"
)

func TestSubmittedImagesReachModelAndRejectTextModel(t *testing.T) {
	image, err := media.New("clipboard.png", "image/png", "png", 1, 1, []byte("immutable compressed bytes"))
	if err != nil {
		t.Fatal(err)
	}
	for _, supported := range []bool{true, false} {
		g, j := &generator{replies: []string{"done"}}, &journal{}
		r := fixture(g, &executor{}, j)
		r.ImageInput, r.Images = supported, []media.Image{image}
		_, err := r.Run(t.Context(), "", emit)
		if !supported {
			if err == nil || len(j.messages) != 0 || len(g.requests) != 0 {
				t.Fatal("unsupported model admitted images", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, m := range g.requests[0].Messages {
			found = found || len(m.Images) == 1 && m.Images[0].Digest == image.Digest
		}
		if !found {
			t.Fatal("submitted image missing from model request")
		}
		if len(j.messages[0].Images) != 1 {
			t.Fatal("user image was not persisted")
		}
	}

	g := &imageRejectingModel{}
	r := fixture(&generator{}, &executor{}, &journal{})
	r.Generator, r.ImageInput, r.Images = g, true, []media.Image{image}
	_, err = r.Run(t.Context(), "Read the attachment", emit)
	var rejection *model.ImageInputError
	if !errors.As(err, &rejection) || len(g.requests) != 1 {
		t.Fatalf("retried an unread user attachment as text: %d calls, %v", len(g.requests), err)
	}
}

func TestToolImagesShareOneCollectionLimit(t *testing.T) {
	image, err := media.New("page.png", "image/png", "png", 1, 1, []byte("snapshot"))
	if err != nil {
		t.Fatal(err)
	}
	e := &executor{}
	for range media.MaxImages + 1 {
		e.outcomes = append(e.outcomes, tool.Result{Images: []media.Image{image}})
	}
	code := fmt.Sprintf(`return await Promise.all(Array.from({length:%d}, (_,i)=>tools.app({action:"inspect_fixture",args:{path:String(i)}})));`, media.MaxImages+1)
	g := &generator{replies: []string{codeCall(code), "Review the admitted images"}}
	r := fixture(g, e, &journal{})
	r.ImageInput = true
	result, err := r.Run(t.Context(), "inspect pages", emit)
	if err != nil || !result.HadToolFailure || len(g.requests) != 2 {
		t.Fatalf("overflow: %+v %v", result, err)
	}
	for _, m := range g.requests[1].Messages {
		if m.Role == "tool" && len(m.Images) == media.MaxImages {
			return
		}
	}
	t.Fatal("earlier images were lost or the collection exceeded the limit")
}
