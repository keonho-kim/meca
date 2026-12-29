// Purpose: Select keyboard hints from actual focus, available targets and worker state.
// Pattern: Presentation projection.
// Usage: Rendering reserves the footer and projects only currently useful key actions.
// Related: internal/tui/session/keys.go, internal/tui/session/files.go, internal/tui/session/input_region.go, internal/tui/view/keymap.go.
package session

import (
	"runtime"

	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/tui/view"
)

func platformKey(standard, mac string) string {
	if localMac() {
		return mac
	}
	return standard
}

func (a *app) shortcuts() []view.Shortcut {
	keys := a.screenShortcuts()
	for i := range keys {
		keys[i].Label = a.language.Text(keys[i].Label)
	}
	return keys
}

func (a *app) screenShortcuts() []view.Shortcut {
	if a.textSelection.Active() {
		// Show the binding available to the app even if the terminal owns Cmd+C.
		copyKey := "Ctrl+C"
		switch {
		case localWindows():
			copyKey = "Ctrl+C / Ctrl+Ins"
		case runtime.GOOS == "linux":
			copyKey = "Ctrl+Shift+C"
		}
		keys := []view.Shortcut{{Key: copyKey, Label: "Copy"}, {Key: "Esc", Label: "Clear selection"}}
		if _, _, ok := a.selectedInputRange(); ok {
			keys = append(keys, view.Shortcut{Key: "Backspace/Delete", Label: "Delete selection"})
		}
		return keys
	}
	if p := a.configPanel; p != nil {
		if p.usage != nil {
			width, _ := a.screen.Size()
			return usageShortcuts(p.usage.details, width)
		}
		return p.shortcuts()
	}
	focus := a.focus()
	if a.page == "chat" && a.team.hud.BoardFocused() {
		return a.team.hud.BoardShortcuts()
	}
	if a.page == "mcp" {
		keys := []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}}
		if a.mcp.cancel != nil {
			return append(keys, view.Shortcut{Key: "Esc", Label: "Cancel"})
		}
		if a.mcp.level == "output" {
			return append(keys, view.Shortcut{Key: "Esc/←", Label: "Back"}, view.Shortcut{Key: "↑/↓", Label: "Scroll"}, view.Shortcut{Key: "PgUp/PgDn", Label: "Page"}, view.Shortcut{Key: "Home/End", Label: "Start/end"})
		}
		if a.mcp.editing {
			return append(keys, view.Shortcut{Key: "Enter", Label: "Apply"}, view.Shortcut{Key: "Esc", Label: "Cancel"}, view.Shortcut{Key: "Ctrl+U", Label: "Clear field"})
		}
		return append(keys, view.Shortcut{Key: "↑/↓", Label: "Select"}, view.Shortcut{Key: "Enter/→", Label: "Open"}, view.Shortcut{Key: "Esc/←", Label: "Back"}, view.Shortcut{Key: "PgUp/PgDn", Label: "Page"}, view.Shortcut{Key: "Home/End", Label: "Start/end"})
	}
	if focus == focusModel {
		return a.modelSettingsShortcuts()
	}
	if focus == focusQueue {
		return a.pendingEditShortcuts()
	}
	shortcuts := []view.Shortcut{{Key: "Ctrl+C", Label: "Exit"}}
	if focus == focusFileConfirmation {
		_, label := a.fileInputAction()
		return append(shortcuts, view.Shortcut{Key: "Y", Label: label}, view.Shortcut{Key: "Shift+N", Label: "Cancel"}, view.Shortcut{Key: "Esc", Label: "Keep writing"})
	}
	if focus == focusFilePreview {
		controls := []view.Shortcut{{Key: "Esc", Label: "Close"}}
		if a.files.filePreview.Full {
			controls = append(controls, view.Shortcut{Key: "Tab", Label: "Split preview"})
		} else {
			controls = append(controls, view.Shortcut{Key: "Enter", Label: "Fullscreen"})
		}
		if a.files.filePreview.IsMarkdown() {
			label := "Show raw"
			if a.files.filePreview.Raw {
				label = "Render"
			}
			controls = append(controls, view.Shortcut{Key: "Shift+R", Label: label})
		}
		controls = append(controls, view.Shortcut{Key: "↑/↓", Label: "Scroll"}, view.Shortcut{Key: "PgUp/PgDn", Label: "Page"}, view.Shortcut{Key: "Home/End", Label: "Start/end"})
		return append(shortcuts, controls...)
	}
	var controls []view.Shortcut
	switch focus {
	case focusChat, focusCommands:
		if focus == focusCommands {
			label := "Run"
			if len(a.compose.commandHints) > 0 {
				if a.compose.commandHints[a.compose.commandIndex].Name[0] != '!' {
					label = "Insert"
				}
				command, err := commands.Parse(a.compose.commandHints[a.compose.commandIndex].Name)
				if err == nil && a.compose.commandHints[a.compose.commandIndex].Name[0] == '!' && !a.canSubmit(command.Kind) {
					label = "Fill only"
				}
			}
			controls = []view.Shortcut{{Key: "Esc", Label: "Close"}, {Key: "Shift+Enter", Label: "Newline"}}
			if len(a.compose.commandHints) > 0 {
				controls = append(controls, view.Shortcut{Key: "Enter", Label: label}, view.Shortcut{Key: "↑/↓", Label: "Select"}, view.Shortcut{Key: "Tab", Label: "Insert"})
			}
		} else {
			controls = a.inputShortcuts()
			controls = append(controls, view.Shortcut{Key: "PgUp/PgDn", Label: "Scroll"}, view.Shortcut{Key: "!", Label: "Commands"}, view.Shortcut{Key: "$", Label: "Skills"}, view.Shortcut{Key: "@", Label: "Browse files"})
		}
	case focusFileInput, focusFileNavigation:
		if focus == focusFileInput {
			controls = a.inputShortcuts()
			controls = append(controls, view.Shortcut{Key: "Esc", Label: "Close"}, view.Shortcut{Key: "Shift+Tab", Label: "Browse"})
		} else {
			controls = []view.Shortcut{{Key: "Esc", Label: "Close"}, {Key: "Shift+Tab", Label: "Input"}}
			if a.files.directoryLoading {
				controls = []view.Shortcut{{Key: "Esc", Label: "Close"}, {Key: "←", Label: "Cancel"}}
				break
			}
			if a.files.find != "" {
				keys := []view.Shortcut{{Key: "Esc", Label: "Cancel"}, {Key: "Ctrl+U", Label: "Clear field"}}
				if a.files.matchesCurrent() {
					keys = append(keys, view.Shortcut{Key: "↑/↓", Label: "Next"}, view.Shortcut{Key: "Enter", Label: "Open"}, view.Shortcut{Key: "Space", Label: "Toggle selection"})
				}
				return append(shortcuts, keys...)
			}
			path, directory := a.files.browser.Target()
			if path != "" {
				controls = append(controls, view.Shortcut{Key: "↑/↓", Label: "Move"}, view.Shortcut{Key: "Space", Label: "Toggle selection"})
				if directory {
					controls = append(controls, view.Shortcut{Key: "Enter/→", Label: "Open"})
				} else {
					controls = append(controls, view.Shortcut{Key: "Tab", Label: "Split preview"}, view.Shortcut{Key: "Enter", Label: "Fullscreen"})
				}
			}
			if a.files.browser.Active > 0 {
				controls = append(controls, view.Shortcut{Key: "←", Label: "Parent"})
			}
			if c := a.files.browser.Current(); c != nil && len(c.Entries) > 0 {
				controls = append(controls, view.Shortcut{Key: "/", Label: "Jump to name"}, view.Shortcut{Key: "Home/End", Label: "Start/end"})
				if c.More {
					controls = append(controls, view.Shortcut{Key: "PgDn", Label: "Next"})
				}
			}
			if c := a.files.browser.Current(); c != nil && c.Offset > 0 {
				controls = append(controls, view.Shortcut{Key: "PgUp", Label: "Previous page"})
			}
		}
	default:
		controls = []view.Shortcut{{Key: "↑/↓", Label: "Select"}, {Key: "Enter", Label: "Confirm"}, {Key: "Esc", Label: "Close"}}
		if a.page == "skills" && a.skills.document == nil && len(a.choices) > 1 {
			controls = append(controls, view.Shortcut{Key: "PgUp/PgDn", Label: "Page"}, view.Shortcut{Key: "Home/End", Label: "Start/end"})
		}
		if a.page == "skills" && a.skills.document != nil {
			controls = []view.Shortcut{{Key: "↑/↓", Label: "Scroll"}, {Key: "PgUp/PgDn", Label: "Page"}, {Key: "Home/End", Label: "Start/end"}, {Key: "Enter", Label: "Back"}, {Key: "Esc/←", Label: "Back"}}
		}
	}
	if focus == focusChat && a.compose.fileSubmission != nil {
		shortcuts = append(shortcuts, view.Shortcut{Key: "Esc", Label: "Cancel send"})
	} else if a.work.state.active() && !a.work.state.stopping() && focus == focusChat {
		label := "Stop"
		if !a.work.state.agent() {
			label = "Cancel connection"
		}
		shortcuts = append(shortcuts, view.Shortcut{Key: "Esc", Label: label})
		filtered := controls[:0]
		for _, c := range controls {
			if c.Key != "Esc" {
				filtered = append(filtered, c)
			}
		}
		controls = filtered
	}
	if focus == focusChat && a.team.mode == work.Swarm {
		controls = append(controls, a.team.hud.VisibilityShortcut())
	}
	if focus == focusChat && a.team.mode == work.Swarm && a.team.hud.HasAssignments() {
		controls = append(controls, view.Shortcut{Key: "F3", Label: "Board"})
	}
	if a.hasToolDetails() && (focus == focusChat || focus == focusFileInput) {
		label := "Fold tools"
		if a.chat.output.Collapsed {
			label = "Expand tools"
		}
		controls = append(controls, view.Shortcut{Key: "Ctrl+O", Label: label})
		if a.chat.output.HasOpenTools() {
			controls = append(controls, view.Shortcut{Key: "Ctrl+PgUp/PgDn", Label: "Page"})
		}
	}
	if a.canEditPending() {
		controls = append(controls, view.Shortcut{Key: "Shift+↑/←", Label: "Edit queue"})
	}
	if a.canToggleThinking() {
		controls = append(controls, a.thinkingShortcut())
	}
	return append(shortcuts, controls...)
}

func (a *app) inputShortcuts() []view.Shortcut {
	controls := []view.Shortcut{{Key: "Shift+Enter", Label: "Newline"}, {Key: platformKey("Ctrl+↑/↓", "Opt+↑/↓"), Label: "Input history"}}
	controls = a.appendImageShortcuts(controls)
	label := "Send"
	if a.compose.queued.Paused && !a.work.state.active() && a.compose.editor.Len() == 0 && len(a.compose.images) == 0 {
		label = "Resume recovered requests"
	}
	kind, valid := a.previewInput()
	if !valid {
		return controls
	}
	if kind == commands.Quit {
		return append(controls, view.Shortcut{Key: "Enter", Label: a.commandEnterLabel(kind)})
	}
	if a.page == "files" && (kind == commands.Message || kind == commands.Empty) {
		label = "Review send"
	}
	if a.work.state.agent() && a.work.state.active() && !a.work.state.stopping() && (kind == commands.Message || kind == commands.Empty) {
		if a.page == "files" {
			label = "Review steer"
		} else {
			label = "Steer"
		}
		controls = append(controls, view.Shortcut{Key: "Enter", Label: label})
		label := "Queue follow-up"
		if a.page == "files" {
			label = "Review queue"
		}
		controls = append(controls, view.Shortcut{Key: "Tab", Label: label})
		return controls
	}
	if a.work.state.active() && !a.canSubmit(kind) {
		return controls
	}
	if kind != commands.Message && kind != commands.Empty {
		label = a.commandEnterLabel(kind)
	}
	return append(controls, view.Shortcut{Key: "Enter", Label: label})
}

func (a *app) commandEnterLabel(kind commands.Kind) string {
	switch kind {
	case commands.Quit:
		if a.files.filePreview != nil {
			return "Close"
		}
		if a.page != "chat" {
			return "Back"
		}
		if a.work.state.active() {
			return "quit"
		}
		return "Exit"
	case commands.Exit:
		return "Exit"
	case commands.NewSession:
		return "New conversation"
	default:
		return "Run"
	}
}
