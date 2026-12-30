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
	"github.com/keonho-kim/meca/internal/commands/conversation"
	"github.com/keonho-kim/meca/internal/commands/headless"
	requestinput "github.com/keonho-kim/meca/internal/commands/input"
	"github.com/keonho-kim/meca/internal/commands/startup"
	"github.com/keonho-kim/meca/internal/config"
	"github.com/keonho-kim/meca/internal/config/credentials"
	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/locale"
	"github.com/keonho-kim/meca/internal/provider/diagnostic"
	"github.com/keonho-kim/meca/internal/provider/setup"
	"github.com/keonho-kim/meca/internal/runtime/workspace"
	"github.com/keonho-kim/meca/internal/storage/sqlite"
	"github.com/keonho-kim/meca/internal/tools/browser"
)

func runHeadless(ctx context.Context, mode startup.Mode, cfg config.Config, home string, vault *credentials.Vault, sessions *sqlite.Sessions, web *browser.Engine) (err error) {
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
	id := store.Session().ID
	if mode.Export {
		if err := store.ClaimSession(); err != nil {
			return err
		}
		return store.Export(ctx, id, os.Stdout)
	}
	if err = workspace.Claim(ctx, store, mode.Execution); err != nil {
		return err
	}
	selected, _, err := conversation.Selection(ctx, store, id, cfg.Model)
	if err != nil {
		return err
	}
	if selected.Model == "" {
		return faults.Errorf(diagcatalog.MecaSelectAModelWithModelBeforeUsing)
	}
	prepared, err := setup.Prepare(ctx, selected.Connection, "", selected.Model, conversation.ModelDefaults(cfg), selected, vault)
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
			_, err = fmt.Fprintln(os.Stdout, locale.Resolve(ctx, cfg.Language).Text("Model connection diagnostics passed"))
		}
		return err
	}
	project := workspace.New(mode.Project, home, vault.State, vault, web, nil)
	project.EnableDesktop = true
	project.MCP.NonInteractive = true
	defer func() { err = errors.Join(err, project.Close()) }()
	executor, err := project.Tools(nil)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, executor.Close()) }()
	submission, err := requestinput.FromFiles(ctx, mode.Project, text, mode.ImagePaths)
	if err != nil {
		return err
	}
	options := agentrequest.Options{Runtime: project.Runtime(store, executor, cfg, selected), Generator: prepared.Client}
	options.BindInput(ctx, submission, nil)
	executionMode, err := store.ExecutionMode(ctx)
	if err != nil {
		return err
	}
	return headless.Run(ctx, project.Team(store, executor.Services()), executionMode, options, os.Stdout, mode.Output == "json")
}
