//go:build !server

// Purpose: Compose saved connections, session resources and noninteractive request presentation.
// Pattern: Composition Root.
// Usage: meca [path] -p prompt; meca --mode team --format json prompt; meca --session ID --export.
// Related: internal/commands/headless/run.go, internal/provider/setup/setup.go.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/keonho-kim/meca/internal/agent/prompt"
	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/headless"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	"github.com/keonho-kim/meca/internal/config/prompts"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/mcp"
	"github.com/keonho-kim/meca/internal/provider/diagnostic"
	"github.com/keonho-kim/meca/internal/provider/setup"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
	"github.com/keonho-kim/meca/internal/tools/local"
)

func runHeadless(ctx context.Context, mode startup.Mode, cfg config.Config, home, state string, sessions *sqlite.Sessions, web *browser.Engine) (err error) {
	text := mode.Prompt
	if !mode.Export && !mode.Diagnose {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			body, readErr := readPrompt(ctx, os.Stdin)
			if readErr != nil {
				return readErr
			}
			if len(body) > 0 {
				text = string(body) + "\n\n" + text
			}
		}
		if strings.TrimSpace(text) == "" {
			return faults.Errorf(diagcatalog.MecaNoninteractiveModeRequiresAPromptOrStdin)
		}

	}
	var store *sqlite.Store
	if mode.Session != "" {
		store, err = sessions.Open(ctx, mode.Project, mode.Session)
	} else {
		store, err = sessions.Create(ctx, mode.Project, mode.Display)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	lease, err := store.LeaseSession()
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	id := store.Session().ID
	if mode.Export {
		return store.Export(ctx, id, os.Stdout)
	}
	if err = restoreConversation(ctx, store, mode.Execution); err != nil {
		return err
	}
	selected, err := store.Selection(ctx, id)
	if err != nil {
		return err
	}
	if selected.InheritsDefault() && cfg.Model != nil {
		selected, err = cfg.Model.Selection()
		if err != nil {
			return err
		}
	}
	if selected.Model == "" {
		return faults.Errorf(diagcatalog.MecaSelectAModelWithModelBeforeUsing)
	}
	vault := &credentials.Vault{State: state}
	connections := mcp.New(state, mode.Project, vault)
	connections.NonInteractive = true
	defer connections.Close()
	prepared, err := setup.Prepare(ctx, selected.Connection, "", selected.Model, setup.Defaults{ContextLength: cfg.ContextLength, Thinking: cfg.Thinking}, selected, vault)
	if err != nil {
		return err
	}
	defer prepared.Client.Close()
	selected = *prepared.Selection
	if selected.Identity != nil {
		selected.Identity.Redact(vault.Redact)
	}
	if selected.Details != nil {
		selected.Details.Notice = vault.Redact(selected.Details.Notice)
	}
	if err = store.SaveSelection(ctx, id, selected); err != nil {
		return err
	}
	if mode.Diagnose {
		inference := cfg.InferenceSettings()
		_, err := diagnostic.Check(ctx, prepared.Client, selected.Model, selected.ThinkingSupported, selected.Details != nil && selected.Details.Reasoning != nil && selected.Details.Reasoning.Enabled(), &inference)
		if mode.Output == "json" {
			report := struct {
				Kind   string `json:"kind"`
				Passed bool   `json:"passed"`
				Error  string `json:"error,omitempty"`
			}{Kind: "diagnostic", Passed: err == nil}
			if err != nil {
				report.Error = vault.Redact(err.Error())
			}
			err = errors.Join(err, json.NewEncoder(os.Stdout).Encode(report))
		} else if err == nil {
			_, err = fmt.Fprintln(os.Stdout, "Model diagnostic passed")
		}
		return err
	}
	executor, err := local.NewExecutor(mode.Project, home, state, vault.Redact, local.Options{MCP: connections, Browser: web, RedactRange: vault.RedactRange, RedactionVersion: vault.RedactionVersion, NewChunkMask: vault.NewChunkMask})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	submission, err := requestinput.FromFiles(ctx, mode.Project, text, mode.ImagePaths)
	if err != nil {
		return err
	}
	options := agentrequest.Options{Runtime: agentrequest.Runtime{Config: cfg, Selection: selected, Session: store.Session(),
		Tools: executor, Skills: executor.Skills(), Store: store, Vault: vault,
		LoadPrompts: func() (prompt.Templates, error) { return prompts.Load(state) }}, Generator: prepared.Client}
	options.BindInput(ctx, submission, nil)
	executionMode, err := store.ExecutionMode(ctx)
	if err != nil {
		return err
	}
	return headless.Run(ctx, teamService(store, home, state, vault, web, nil, connections, executor.Services()), executionMode, options, os.Stdout, mode.Output == "json")
}
