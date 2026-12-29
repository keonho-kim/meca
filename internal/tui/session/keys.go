// Purpose: Route focused keyboard input into local commands, editor actions and menus.
// Pattern: Event Loop input handler.
// Usage: Called only by the terminal loop for tcell key events.
// Related: internal/tui/session/app.go, internal/tui/session/menus.go, internal/tui/input/editor.go, internal/tui/session/tool_folding.go.
package session

import (
	"github.com/gdamore/tcell/v3"
	"github.com/keonho-kim/meca/internal/agent/work"
	"github.com/keonho-kim/meca/internal/commands"
	"github.com/keonho-kim/meca/internal/tui/input"
)

func (a *app) keyEvent(e *tcell.EventKey) {
	if !e.Pressed() {
		return
	}
	a.scrollbar.dragging = false
	if a.paste {
		a.pasteKey(e)
		return
	}
	e = input.NormalizeKey(e)
	if a.windowsPaste(e) {
		return
	}
	if a.question != nil {
		a.inputMCPKey(e)
		return
	}
	if (a.configPanel == nil && a.pendingDeleteKey(e)) || a.selectionKey(e) {
		return
	}
	if a.configPanel != nil {
		if input.ExitKey(e) {
			a.requestExit()
		} else if a.configPanel.usage != nil && e.Key() == tcell.KeyRune && e.Str() == " " {
			a.usageKey(tcell.KeySpace)
		} else {
			a.configKey(e.Key())
		}
		return
	}
	if a.page == "chat" && a.team.mode == work.Swarm && (a.team.hud.BoardFocused() || a.focus() == focusChat) && !input.ExitKey(e) {
		if e.Key() == tcell.KeyF2 && e.Modifiers() == 0 {
			a.clearSelection()
			a.team.hud.ToggleVisibility()
			return
		}
		if (a.team.hud.Visible() || e.Key() == tcell.KeyF3) && (e.Key() != tcell.KeyF3 || e.Modifiers() == 0) && a.team.hud.BoardKey(e.Key()) {
			a.clearSelection()
			return
		}
	}
	a.stopNotice = ""
	if input.ExitKey(e) {
		a.requestExit()
		return
	}
	if a.focus().composer() {
		e = a.composerShortcut(e)
	}
	if a.imageKey(e) {
		return
	}
	if input.ControlKey(e, tcell.KeyCtrlG) && a.canToggleThinking() {
		a.toggleThinking()
		return
	}
	if a.pendingEditKey(e) {
		return
	}
	focus := a.focus()
	if focus == focusFileConfirmation {
		a.fileSendKey(e)
		return
	}
	if a.page == "mcp" {
		a.mcpKey(e)
		return
	}
	if a.exitCommandKey(e, focus) {
		return
	}
	if focus == focusModel {
		a.modelSettingsKey(e)
		return
	}
	if input.ControlKey(e, tcell.KeyCtrlO) && focus.composer() {
		a.toggleToolDetails()
		return
	}
	if focus == focusFilePreview && e.Key() == tcell.KeyEscape {
		a.previewKey(e)
		return
	}
	if e.Key() == tcell.KeyEscape && a.escapeKey(focus) {
		return
	}
	switch focus {
	case focusFilePreview:
		a.previewKey(e)
	case focusFileNavigation:
		a.fileKey(e)
	default:
		if focus.composer() {
			a.composerKey(e, focus)
		} else {
			a.menuKey(e)
		}
	}
}

func (a *app) exitCommandKey(e *tcell.EventKey, focus focusKind) bool {
	if e.Key() != tcell.KeyEnter || e.Modifiers()&tcell.ModShift != 0 {
		return false
	}
	text := a.menuInput.String()
	if focus.composer() {
		text = a.compose.editor.String()
	}
	command, err := commands.Parse(text)
	if err != nil || command.Kind != commands.Exit && command.Kind != commands.NewSession {
		return false
	}
	a.newSession = command.Kind == commands.NewSession
	a.requestExit()
	return true
}

func (a *app) escapeKey(focus focusKind) bool {
	if focus == focusFileNavigation && a.files.find != "" {
		a.files.find = ""
		return true
	}
	if focus == focusFileInput || focus == focusFileNavigation {
		a.closeFiles()
		return true
	}
	if a.compose.commandOpen {
		a.closeCommandHints()
		return true
	}
	if a.files.directoryLoading {
		a.files.cancelDirectory()
		return true
	}
	if a.compose.fileSubmission != nil {
		a.compose.fileSubmission = nil
		a.status = ""
		return true
	}
	if a.work.state.active() && !a.work.state.agent() {
		a.interruptSetup()
		return true
	}
	if focus.page() == "chat" && a.work.state.agent() && a.work.state.active() {
		a.interruptTask()
		return true
	}
	return false
}
