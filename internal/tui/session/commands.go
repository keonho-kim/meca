// Purpose: Handle submitted local commands and dispatch chat tasks.
// Pattern: Command use case.
// Usage: Session key handlers and command completion call submit.
// Related: internal/commands/parse.go, internal/tui/session/tasks.go, internal/tui/session/menus.go.
package session

import (
	"github.com/keonho-kim/meca/internal/commands"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
)

func (a *app) submit() {
	if a.imagePasteBusy {
		return
	}
	command, err := a.inputCommand()
	if err != nil {
		a.fail(err)
		return
	}
	if a.page == "files" && a.files.browser.Input {
		if command.Kind == commands.Message || command.Kind == commands.Empty {
			a.closeFiles()
		}
	}
	a.submitCommand(command)
}

func (a *app) submitCommand(command commands.Command) {
	if command.Kind == commands.Empty {
		if a.page == "chat" && a.compose.queued.Paused && !a.work.state.active() && len(a.compose.queued.Messages) > 0 {
			if a.connection.client == nil || a.connection.selection.Model == "" {
				a.status = a.language.Text("Select a model using !model")
				return
			}
			a.compose.queued.Paused = false
			a.finishPending(true)
		}
		return
	}
	if command.Kind == commands.Exit {
		a.requestExit()
		return
	}
	if command.Kind == commands.NewSession {
		a.newSession = true
		a.requestExit()
		return
	}
	if command.Kind == commands.Quit {
		if a.work.state.active() {
			a.page = "quit"
			a.choices = []string{"Keep working", "Cancel task and exit"}
			a.choice = 0
			return
		}
		a.exit = true
		return
	}
	if command.Kind == commands.Mode || command.Kind == commands.Config || command.Kind == commands.Usage {
		a.compose.editor.Set("")
		a.closeCommandHints()
		if command.Kind == commands.Mode {
			a.configPanel = &configPanel{mode: a.team.mode, value: a.opts.Config.SwarmConcurrency}
		} else if command.Kind == commands.Usage {
			a.showUsage(true)
		} else {
			a.showConfig()
		}
		return
	}
	if command.Kind == commands.Message && a.files.fileSelectionBusy {
		a.compose.fileSubmission = &fileSubmission{command: command, revision: a.compose.editor.Revision()}
		a.status = a.language.Text("Saving selected paths before sending")
		return
	}
	a.compose.fileSubmission = nil
	if a.work.state.agent() && a.work.state.active() && command.Kind == commands.Message {
		if len(a.compose.images) > 0 {
			a.reserveMessage(command.Argument)
			return
		}
		a.steerInput(command.Argument)
		return
	}
	if !a.canSubmit(command.Kind) {
		a.status = a.language.Text("One task is already active; draft preserved")
		return
	}
	switch command.Kind {
	case commands.MCP:
		a.openMCP()
	case commands.Skills:
		a.openSkills()
	case commands.Model:
		a.openModel()
	case commands.Language:
		a.openLanguage()
	case commands.Directory:
		a.openFiles(command.Argument)
	case commands.Compact:
		if a.connection.client == nil || a.connection.selection.Model == "" {
			a.status = a.language.Text("Select a model using !model")
			return
		}
		a.startRequest(requestinput.Request{CompactOnly: true})
	case commands.Message:
		if a.connection.client == nil || a.connection.selection.Model == "" {
			a.status = a.language.Text("Select a model using !model")
			return
		}
		a.files.cancelDirectory()
		a.page = "chat"
		if !a.dispatchRequest(requestinput.Capture(command.Argument, a.selectedPaths(), a.compose.images...)) {
			return
		}
		a.clearDraftImages()
	}
	a.compose.editor.Set("")
	a.closeCommandHints()
}

func (a *app) canSubmit(kind commands.Kind) bool {
	return !a.work.state.active() || kind == commands.Config || kind == commands.Usage || kind == commands.Mode || kind == commands.Directory || kind == commands.Skills || kind == commands.Exit || kind == commands.NewSession
}
