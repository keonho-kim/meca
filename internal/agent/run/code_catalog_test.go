// Purpose: Verify catalog construction within model capabilities and memory limits.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/agent/run.
// Related: internal/agent/run/images.go, internal/agent/run/context.go, internal/agent/run/context_catalog.go.
package run

import (
	"context"
	"strconv"
	"strings"
	"testing"

	modelapi "github.com/keonho-kim/meca/internal/agent/model"
	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/policy"
	"github.com/keonho-kim/meca/internal/processmemory"
	"github.com/keonho-kim/meca/internal/processmemory/memorytest"
)

type imageCatalogTools struct{ *executor }

func (e imageCatalogTools) Definitions() []toolapi.Definition {
	return append(e.executor.Definitions(), toolapi.Definition{Native: true, Name: "view_image", Description: "Read image pixels", Effect: policy.Read})
}

type imageRejectingModel struct{ requests []modelapi.Request }

func (g *imageRejectingModel) Generate(_ context.Context, request modelapi.Request, emit func(modelapi.Event) error) error {
	g.requests = append(g.requests, request)
	if len(g.requests) == 1 {
		return &modelapi.ImageInputError{}
	}
	return emit(modelapi.Event{Delta: "Image input is unavailable", Done: true})
}

func TestCodeCatalogRefreshesAfterImageRejection(t *testing.T) {
	g := &imageRejectingModel{}
	r := fixture(&generator{}, &executor{}, &journal{})
	r.Generator, r.Tools, r.ImageInput = g, imageCatalogTools{&executor{}}, true
	if _, err := r.Run(t.Context(), "Inspect available input", emit); err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 2 {
		t.Fatalf("requests=%d", len(g.requests))
	}
	for i, request := range g.requests {
		if len(request.Tools) != 1 {
			t.Fatal("missing code tool declaration")
		}
		available := strings.Contains(request.Tools[0].Description, `action:"image"`)
		if available != (i == 0) {
			t.Fatalf("request %d retained stale image capability", i)
		}
	}
}

func TestCatalogMemoryAdmissionPrecedesConstruction(t *testing.T) {
	available := memorytest.AvailableContext()
	occupied := processmemory.NewContextLease()
	defer occupied.Close()
	if err := occupied.Resize(available - (64 << 10)); err != nil {
		t.Fatal(err)
	}
	memory := processmemory.NewContextLease()
	defer memory.Close()
	// Use many distinct callable signatures. Long descriptions alone are lazy.
	definitions := make([]toolapi.Definition, 512)
	for i := range definitions {
		definitions[i] = toolapi.Definition{Name: "operation_" + strconv.Itoa(i), Description: strings.Repeat("x", 180)}
	}
	s := execution{context: contextState{contextMemory: memory, definitions: definitions}}
	if err := s.refreshCodeDefinition(); err == nil {
		t.Fatal("oversized catalog was built without available capacity")
	}
	if s.context.codeDefinition.Description != "" || s.context.catalogBytes != 0 {
		t.Fatal("failed catalog construction retained new state")
	}
	occupied.Close()
	if err := s.refreshCodeDefinition(); err != nil {
		t.Fatal("released capacity could not be reused", err)
	}
	if len(s.context.codeDefinition.Description) == 0 || s.context.catalogBytes != int64(len(s.context.codeDefinition.Description)) {
		t.Fatal("catalog accounting does not cover its actual description")
	}
}
