// Purpose: Embed profile-specific Markdown guidance and validate editable prompt files.
// Pattern: Simple Module (prompt assets).
// Usage: Startup publishes missing defaults, installation refreshes them and tasks load the selected ~/.meca/prompts profile.
// Related: internal/agent/prompt/defaults/, internal/config/prompts/prompts.go.
package prompt

import (
	_ "embed"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
)

const MaxTemplateBytes = 16 * 1024 * 1024

//go:embed defaults/common.md
var common string

//go:embed defaults/system.md
var workerTemplate string

//go:embed defaults/compaction.md
var compactionDefault string

//go:embed defaults/team.md
var teamSupplement string

//go:embed defaults/swarm.md
var parent string

//go:embed defaults/child.md
var delegatedTemplate string

// Translate the placeholder only in shipped templates, leaving user edits untouched.
func hostPrompt(source string) string {
	if runtime.GOOS == "windows" {
		return strings.ReplaceAll(source, "$MECA_SCRATCH", "$env:MECA_SCRATCH")
	}
	return source
}

var worker = hostPrompt(workerTemplate)
var Delegated = hostPrompt(delegatedTemplate)

var systemDefault = common + "\n" + worker
var teamDefault = systemDefault + "\n" + teamSupplement
var swarmDefault = common + "\n" + parent

// ForAssignment replaces the independent worker's startup instructions only
// for shipped defaults. Never remove user edits or the equal-peer contract.
func ForAssignment(system string) string {
	switch system {
	case systemDefault:
		return common + "\n" + Delegated
	case teamDefault:
		return common + "\n" + Delegated + "\n" + teamSupplement
	default:
		return system + "\n\n" + Delegated
	}
}

type Profile string

const (
	Single Profile = "single"
	Team   Profile = "team"
	Swarm  Profile = "swarm"
)

func Profiles() []Profile     { return []Profile{Single, Team, Swarm} }
func (p Profile) Valid() bool { return slices.Contains(Profiles(), p) }

type Templates struct {
	System, Compaction string
}

func Defaults() Templates { return DefaultsFor(Single) }

func DefaultsFor(profile Profile) Templates {
	system := systemDefault
	if profile == Team {
		system = teamDefault
	} else if profile == Swarm {
		system = swarmDefault
	}
	return Templates{System: system, Compaction: compactionDefault}
}

// Files exposes the fixed prompt fields for bootstrap publication and explicit loading.
func (t *Templates) Files() map[string]*string {
	return map[string]*string{
		"system.md": &t.System, "compaction.md": &t.Compaction,
	}
}

func CheckTemplate(text string) error {
	if strings.TrimSpace(text) == "" || len(text) > MaxTemplateBytes || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return faults.Errorf(diagcatalog.PromptPromptMustBeNonemptyUTFMarkdownWithin, MaxTemplateBytes)
	}
	return nil
}
