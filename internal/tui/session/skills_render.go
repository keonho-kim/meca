// Purpose: Render bounded skill preview windows and rebuild layout after geometry changes.
// Pattern: Terminal projection with one cancellable layout worker.
// Usage: The session renderer calls renderSkills on its event loop.
// Related: internal/tui/session/skills.go, internal/tui/view/preview.go.
package session

import "github.com/keonho-kim/meca/internal/tui/view"

func (a *app) renderSkills(w, h int) {
	display := a.menuDisplay(a.language.Text("Skills"))
	visible := view.MenuRows(h)
	if doc := a.skills.document; doc != nil {
		if a.skills.width != w && !a.skills.busy {
			ctx, job := a.beginSkillJob()
			document := *doc
			a.workers.Add(1)
			go func() {
				defer a.workers.Done()
				lines, err := view.BuildPreview(ctx, document.Body, max(12, w), false)
				_ = a.post(a.ctx, notice{Skills: &skillNotice{document: &document, preview: lines, width: w, err: err, job: job, layoutOnly: true}})
			}()
		}
		display.Title = doc.Name + "  ·  " + doc.Source
		display.Total = a.skills.preview.Count()
		a.previewOffset = min(a.previewOffset, max(0, display.Total-visible))
		display.Selected = a.previewOffset
		display.Preview = a.skills.preview.Window(a.previewOffset, visible)
	} else {
		display.Offset = max(0, a.choice-visible+1)
		for i := display.Offset; i < min(display.Offset+visible, len(a.choices)); i++ {
			row := view.MenuRow{Label: a.choices[i]}
			if i < len(a.skills.page.Items) {
				item := a.skills.page.Items[i]
				row.Label = "$" + item.Name
				row.Value = item.Description
				row.Badge = item.Source
			}
			display.Rows = append(display.Rows, row)
		}
	}
	a.headerTitle = display.Title
	view.Menu(a.screen, display, w, h)
}
