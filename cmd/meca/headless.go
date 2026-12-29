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

	"github.com/keonho-kim/meca/internal/commands/agentrequest"
	"github.com/keonho-kim/meca/internal/commands/headless"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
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
	if err := store.ClaimSession(); err != nil {
		return err
	}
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
	selected, err = cfg.Model.Resolve(selected)
	if err != nil {
		return err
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
	selected = prepared.Selection.Redacted(vault.Redact)
	if err = store.SaveSelection(ctx, id, selected); err != nil {
		return err
	}
	if mode.Diagnose {
		inference := cfg.InferenceSettings()
		_, err := diagnostic.Check(ctx, prepared.Client, selected, &inference)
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
	workspace := workspaceTools{home: home, state: state, vault: vault, connections: connections, web: web}
	executor, err := workspace.executor(mode.Project, local.Options{})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	submission, err := requestinput.FromFiles(ctx, mode.Project, text, mode.ImagePaths)
	if err != nil {
		return err
	}
	options := agentrequest.Options{Runtime: workspace.runtime(store, executor, cfg, selected), Generator: prepared.Client}
	options.BindInput(ctx, submission, nil)
	executionMode, err := store.ExecutionMode(ctx)
	if err != nil {
		return err
	}
	return headless.Run(ctx, workspace.team(store, executor.Services()), executionMode, options, os.Stdout, mode.Output == "json")
}
