// Purpose: Select a new or persisted conversation and revalidate existing project directories.
// Pattern: Startup presentation flow.
// Usage: Called by cmd/meca with a project-filtered or global conversation query.
// Related: internal/storage/sqlite/conversations.go, internal/commands/startup/parse.go, internal/tui/view/styles.go, internal/tui/view/keymap.go.
package startup

import (
	"context"
	"strings"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	sessionstate "github.com/keonho-kim/meca/internal/storage/session"
	"github.com/keonho-kim/meca/internal/tui/input"
	"github.com/keonho-kim/meca/internal/tui/locale"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func Select(ctx context.Context, screen tcell.Screen, load Conversations, newConversation sessionstate.Session, preference config.Language, catalog ...Catalog) (sessionstate.Session, bool, error) {
	var filter, titleEditor input.Editor
	renaming := false
	branchBack := -1
	searching, all := false, false
	original := load
	lang := locale.Resolve(ctx, preference)
	events := screen.EventQ()
	offset, index := 0, -1
	status, typed := "", ""
	conversations, err := load(ctx, offset, 100)
	if err != nil {
		return sessionstate.Session{}, false, err
	}
	var actions Catalog
	if len(catalog) > 0 {
		actions = catalog[0]
	}
	// Keep one selection policy for query edits, scope changes and renamed rows.
	refresh := func(position int) error {
		load = original
		index, offset = -1, 0
		if searching {
			rows, err := actions.Find(ctx, filter.String())
			if err != nil {
				return err
			}
			load = Pages(rows)
			position = min(position, max(0, len(rows)-1))
			index, offset = position%100, position/100*100
		}
		conversations, err = load(ctx, offset, 100)
		status, typed = "", ""
		return err
	}
	for {
		screen.Clear()
		w, totalHeight := screen.Size()
		selected := index >= 0 && index < len(conversations) && conversations[index].Unavailable == ""
		shortcuts := pickerKeys(lang, actions, selected, searching, renaming, branchBack >= 0)
		footer := view.LayoutKeymap(shortcuts, w, min(view.MaxKeymapRows, max(0, totalHeight-5)))
		h := totalHeight - footer.Rows()
		first := 0
		if offset == 0 && !searching {
			first = -1
		}
		display := view.StartupDisplay{
			Project: newConversation.DisplayRoot, All: all, Rows: conversations,
			Selected: index, Offset: offset, Status: status,
			BranchBack: branchBack,
		}
		if searching {
			display.Search = &filter
		}
		if renaming {
			display.Rename = &titleEditor
		}
		view.Startup(screen, lang, display, w, h)
		footer.Draw(screen, h)
		screen.Show()
		select {
		case <-ctx.Done():
			return sessionstate.Session{}, false, nil
		case event := <-events:
			switch e := event.(type) {
			case *tcell.EventResize:
				screen.Sync()
			case *tcell.EventKey:
				if !e.Pressed() {
					continue
				}
				e = input.NormalizeKey(e)
				if input.ExitKey(e) {
					return sessionstate.Session{}, false, nil
				}
				if e.Key() == tcell.KeyUp || e.Key() == tcell.KeyDown || e.Key() == tcell.KeyHome || e.Key() == tcell.KeyEnd {
					status = ""
				}
				if selected {
					row := conversations[index]
					if branchBack >= 0 {
						status = ""
						switch e.Key() {
						case tcell.KeyEscape:
							branchBack = -1
						case tcell.KeyUp:
							branchBack++
						case tcell.KeyDown:
							branchBack = max(0, branchBack-1)
						case tcell.KeyEnter:
							selected, err := actions.Branch(ctx, row, branchBack)
							if err == nil {
								return selected, true, nil
							}
							status = err.Error()
						}
						continue
					}
					if actions.Branch != nil && !renaming && input.ControlKey(e, tcell.KeyCtrlB) {
						branchBack = 0
						status = ""
						continue
					}
					if actions.Save != nil && !renaming && input.ControlKey(e, tcell.KeyCtrlR) {
						renaming = true
						titleEditor.Set("")
						status = ""
						continue
					}
					if renaming && e.Key() == tcell.KeyEscape {
						renaming = false
						continue
					}
					if renaming && e.Key() != tcell.KeyEnter {
						if e.Key() != tcell.KeyRune || titleEditor.Len() < 80 {
							input.EditKey(&titleEditor, e)
						}
						continue
					}
					if renaming || actions.Save != nil && input.ControlKey(e, tcell.KeyCtrlP) {
						if renaming {
							row.Summary = strings.TrimSpace(titleEditor.String())
						} else {
							row.Pinned = !row.Pinned
							row.Summary = strings.Join(strings.Fields(row.Summary), " ")
							if row.Summary == "" {
								row.Summary = lang.Text("New conversation")
							}
						}
						if err := actions.Save(ctx, row); err != nil {
							status = err.Error()
							continue
						}
						conversations[index] = row
						if renaming && searching {
							if err := refresh(offset + index); err != nil {
								return sessionstate.Session{}, false, err
							}
						}
						renaming = false
						status = ""
						continue
					}
				}
				if actions.Scope != nil && e.Key() == tcell.KeyTab {
					next, err := actions.Scope(ctx, !all)
					if err != nil {
						status = err.Error()
						continue
					}
					original, all = next, !all
					if err := refresh(0); err != nil {
						return sessionstate.Session{}, false, err
					}
					continue
				}
				if actions.Find != nil && !searching && (input.ControlKey(e, tcell.KeyCtrlF) || e.Key() == tcell.KeyRune && e.Str() == "/" && typed == "") {
					searching = true
					if err := refresh(0); err != nil {
						return sessionstate.Session{}, false, err
					}
					continue
				}
				if searching && e.Key() != tcell.KeyUp && e.Key() != tcell.KeyDown && e.Key() != tcell.KeyEnter {
					if e.Key() == tcell.KeyEscape {
						filter.Set("")
						searching = false
					} else {
						if e.Key() != tcell.KeyRune || filter.Len() < 128 {
							input.EditKey(&filter, e)
						}
					}
					if err := refresh(0); err != nil {
						return sessionstate.Session{}, false, err
					}
					continue
				}
				switch e.Key() {
				case tcell.KeyEscape:
					return sessionstate.Session{}, false, nil
				case tcell.KeyRune:
					typed += e.Str()
					if typed == ":q" {
						return sessionstate.Session{}, false, nil
					}
					if !strings.HasPrefix(":q", typed) && len(commands.Suggestions(typed, lang.Text)) == 0 {
						typed = ""
					}
				case tcell.KeyHome:
					index = first
				case tcell.KeyEnd:
					index = max(first, len(conversations)-1)
				case tcell.KeyUp:
					if index > first {
						index--
					} else if offset > 0 {
						offset = max(0, offset-100)
						conversations, err = load(ctx, offset, 100)
						if err != nil {
							return sessionstate.Session{}, false, err
						}
						index = max(0, len(conversations)-1)
					}
				case tcell.KeyDown:
					if index < len(conversations)-1 {
						index++
					} else if len(conversations) == 100 {
						next, queryErr := load(ctx, offset+100, 100)
						if queryErr != nil {
							return sessionstate.Session{}, false, queryErr
						}
						if len(next) > 0 {
							offset += 100
							conversations = next
							index = 0
						}
					}
				case tcell.KeyEnter:
					command, parseErr := commands.Parse(typed)
					if parseErr == nil && command.Kind == commands.Exit {
						return sessionstate.Session{}, false, nil
					}
					if index == -1 {
						return newConversation, true, nil
					}
					if len(conversations) == 0 {
						continue
					}
					if reason := conversations[index].Unavailable; reason != "" {
						status = reason
						continue
					}
					selected := conversations[index].Session
					project, _, pathErr := startup.ResolveProject(selected.ProjectRoot, selected.ProjectRoot)
					if pathErr != nil {
						status = pathErr.Error()
						continue
					}
					if project != selected.ProjectRoot {
						status = lang.Text("Project location changed; refusing to replace the original root")
						continue
					}
					return selected, true, nil
				}
			case *tcell.EventError:
				return sessionstate.Session{}, false, faults.Errorf(diagcatalog.StartupTerminal, e)
			}
		}
	}
}
