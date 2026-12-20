// Purpose: Measure paired local-model samples separately from deterministic verification.
// Pattern: Opt-in evaluation command.
// Usage: go run ./scripts/contexteval -model <loaded-id> -repeats 3 -output .local/context-eval.json.
// Related: scripts/contexteval/evaluate.go, scripts/contexteval/cases.go.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/keonho-kim/meca/internal/agent/context/representation"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/provider/connection"
	"github.com/keonho-kim/meca/internal/provider/discovery"
	"github.com/keonho-kim/meca/internal/provider/httpclient"
	"github.com/keonho-kim/meca/internal/provider/transport"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	endpoint := flag.String("endpoint", "http://localhost:1234", "local LM Studio origin")
	model := flag.String("model", "", "required loaded model identifier")
	repeats := flag.Int("repeats", 3, "paired trials, with alternating variant order")
	output := flag.String("output", ".local/context-eval.json", "private evaluation report")
	only := flag.String("case", "", "optional single case")
	countOnly := flag.Bool("count-only", false, "check measured candidates without generating")
	coldPrefix := flag.Bool("cold-prefix", false, "use one fresh common prefix per pair")
	flag.Parse()
	if *model == "" {
		fmt.Fprintln(os.Stderr, "-model is required")
		flag.Usage()
		os.Exit(2)
	}
	if *repeats < 1 || *repeats > 10 {
		return faults.Errorf(diag.ContextEvalRepetitions)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	conn, err := connection.New(connection.LMStudio, *endpoint)
	if err != nil {
		return err
	}
	metadataHTTP := transport.New("", connection.LMStudio)
	metadata := discovery.Client{Connection: conn, HTTP: metadataHTTP}
	info, err := metadata.PrepareModel(ctx, *model)
	metadataHTTP.Close()
	if err != nil {
		return err
	}
	client, err := httpclient.NewClient(conn, "")
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.BindModel(info); err != nil {
		return err
	}
	var samples []sample
	matched := false
	for _, c := range cases() {
		if err := ctx.Err(); err != nil {
			return err
		}
		if *only != "" && c.name != *only {
			continue
		}
		matched = true
		encoded := representation.Encode(c.body)
		if encoded == c.body {
			fmt.Printf("%s: unchanged; skipping identical paired generations\n", c.name)
			continue
		}
		if !representation.Equivalent(c.body, encoded) {
			return faults.Errorf(diag.ContextEvalRoundTrip, c.name)
		}
		if *countOnly {
			selected := representation.NewSelector(*model, client).Select(ctx, c.body)
			if selected.Err != nil {
				return faults.Errorf(diag.ContextEvalTokenizer, c.name, selected.Err)
			}
			fmt.Printf("%s: body tokens %d -> %d; adopted=%v\n", c.name, selected.Before, selected.After, selected.Content != c.body)
			continue
		}
		for trial := range *repeats {
			order := []bool{false, true}
			prefix := ""
			if *coldPrefix {
				prefix = "Fixture generation tag: " + rand.Text() + ". "
			}
			if trial%2 == 1 {
				order[0], order[1] = order[1], order[0]
			}
			for _, represented := range order {
				if err := ctx.Err(); err != nil {
					return err
				}
				s := evaluate(ctx, client, *model, c, represented, prefix)
				s.Repeat = trial + 1
				samples = append(samples, s)
				report := map[string]any{"model": *model, "endpoint": *endpoint, "context_length": info.ContextWindow, "temperature": 0, "thinking": false, "cold_prefix": *coldPrefix, "max_output_tokens": 16384, "samples": samples}
				if err := save(*output, report); err != nil {
					return err
				}
				fmt.Printf("%s %s #%d correct=%v input=%d calls=%d elapsed=%dms preparation=%dms %s\n", c.name, s.Variant, s.Repeat, s.Correct, s.InputTokens, s.ModelCalls, s.ElapsedMS, s.PreparationMS, s.Error)
			}
		}
	}
	if !matched {
		return faults.Errorf(diag.ContextEvalUnknownCase, *only)
	}
	if *countOnly {
		return nil
	}
	mismatches, failures := sampleOutcomes(samples)
	fmt.Printf("samples=%d answer_mismatches=%d measurement_errors=%d\n", len(samples), mismatches, failures)
	if failures != 0 {
		return faults.Errorf(diag.ContextEvalFailed, *output)
	}
	return nil
}

func save(path string, report any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0600)
}
