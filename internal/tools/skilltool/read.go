// Purpose: Dispatch skill discovery and reads while preserving instruction provenance.
// Pattern: Tool adapter over a scoped skill reader.
// Usage: Local preparation binds the allowed root and shared decoder budget.
// Related: internal/tools/local/skills.go, internal/tools/vision/image.go, internal/skills/reader.go.
package skilltool

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/skills"
	"github.com/keonho-kim/meca/internal/skills/instruction"
	"github.com/keonho-kim/meca/internal/tools/local/catalog"
	"github.com/keonho-kim/meca/internal/tools/observation"
	"github.com/keonho-kim/meca/internal/tools/vision"
)

func Execute(ctx context.Context, reader *skills.Reader, spec catalog.Specification, input catalog.Arguments, images chan struct{}, visionEnabled bool) (result toolapi.Result, resultErr error) {
	var value any
	var err error
	switch spec.Name {
	case "search_skills":
		value, err = reader.Discover(ctx, input.Query, input.Cursor)
	case "load_skill":
		var doc instruction.Document
		doc, err = reader.Load(ctx, instruction.Selector{ID: input.SkillID, Path: input.Path}, false)
		if err == nil {
			encoded, encodeErr := doc.ModelContent()
			result := toolapi.Result{Content: encoded, Summary: "Read skill " + doc.Name, Skill: &doc}
			return result, encodeErr
		}
	case "read_skill_file":
		pos, parseErr := observation.ParseFileCursor(input.Cursor)
		if parseErr != nil {
			return toolapi.Result{}, parseErr
		}
		if pos.Remaining != 0 || pos.Offset > skills.MaxResourceFileBytes {
			return toolapi.Result{}, fault.New(diag.InvalidArgument, diag.InvalidFileOffset)
		}
		file, openErr := reader.OpenFile(ctx, input.SkillID, input.Path)
		if openErr != nil {
			return toolapi.Result{}, openErr
		}
		defer func() { resultErr = errors.Join(resultErr, file.Close()) }()
		resource, readErr := file.ReadPage(ctx, pos.Offset, skills.MaxResourceBytes, pos.Revision)
		if readErr != nil {
			return toolapi.Result{}, readErr
		}
		if resource.Binary && strings.HasPrefix(resource.MediaType, "image/") && pos.Offset == 0 && visionEnabled {
			return vision.Skill(ctx, images, file, "skill:"+input.SkillID+"/"+input.Path)
		}
		value = instruction.ReferencePage{
			Content: resource.Text, MediaType: resource.MediaType, Binary: resource.Binary,
			NextCursor: observation.FileCursor{Revision: resource.Revision, Offset: resource.NextOffset}.Encode(),
		}
		if !resource.Binary {
			result.SkillFile = &instruction.ReferenceRead{ID: file.ID, Path: input.Path, Revision: resource.Revision, Offset: resource.Offset}
		}
	}
	if err != nil {
		return toolapi.Result{}, err
	}
	result.Content, err = json.Marshal(value)
	result.Summary = spec.Label
	return result, err
}
