// Purpose: Persist project and global MCP definitions with revision checks and vault references.
// Pattern: Atomic settings adapter.
// Usage: Runtime lists and updates the user's registered servers.
// Related: internal/config/credentials/persistence.go, internal/mcp/runtime.go.
package mcp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/keonho-kim/meca/internal/config/statefs"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type Server struct {
	Sampling  bool     `json:"sampling,omitempty"`
	Roots     bool     `json:"roots,omitempty"`
	Name      string   `json:"name"`
	Scope     string   `json:"scope"`
	Transport string   `json:"transport"`
	Target    string   `json:"target"`
	Args      []string `json:"args,omitempty"`
	Env       string   `json:"env,omitempty"`
	Disabled  bool     `json:"disabled,omitempty"`
	Revision  string   `json:"revision,omitempty"`
	HasSecret bool     `json:"hasSecret,omitempty"`
	Status    string   `json:"status,omitempty"`
}

type entry struct {
	Server
	Project string `json:"project,omitempty"`
	Ref     string `json:"ref,omitempty"`
}

type Request struct {
	Fresh       bool            `json:"-"`
	Action      string          `json:"action"`
	Server      Server          `json:"server"`
	Secret      string          `json:"secret,omitempty"`
	ClearSecret bool            `json:"clearSecret,omitempty"`
	Params      json.RawMessage `json:"params,omitempty"`
}

var identifier = regexp.MustCompile("^[a-zA-Z0-9_-]{1,64}$")
var variable = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,127}$")

func invalid(reason string) error { return fault.New(diag.InvalidArgument, diag.MCPInvalid, reason) }

func stale() error { return fault.New(diag.FailedPrecondition, diag.MCPStale) }

func budget() error { return fault.New(diag.ResourceExhausted, diag.MCPBudget) }

func validate(s Server) error {
	if !identifier.MatchString(s.Name) || (s.Scope != "global" && s.Scope != "project") {
		return invalid("name or scope")
	}
	if s.Target == "" || len(s.Target) > 2048 || strings.ContainsAny(s.Target, "\x00\n\r") {
		return invalid("target")
	}
	switch s.Transport {
	case "http":
		u, err := url.Parse(s.Target)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || len(s.Args) > 0 || s.Env != "" {
			return invalid("HTTP endpoint without credentials, query or arguments")
		}
		if u.Scheme != "https" && !(u.Scheme == "http" && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())) {
			return invalid("use HTTPS or local HTTP")
		}
	case "stdio":
		if len(s.Args) > 64 || s.Env != "" && !variable.MatchString(s.Env) {
			return invalid("arguments or environment variable")
		}
		for _, arg := range s.Args {
			if len(arg) > 4096 || strings.ContainsRune(arg, 0) {
				return invalid("argument")
			}
		}
	default:
		return invalid("transport")
	}
	return nil
}

const settingsLimit = 2 << 20

func (r *Runtime) match(entries []entry, s Server) int {
	return slices.IndexFunc(entries, func(e entry) bool {
		return e.Name == s.Name && (s.Scope == "" || e.Scope == s.Scope) && (e.Project == "" || e.Project == r.project)
	})
}

func (r *Runtime) update(ctx context.Context, q Request) (any, error) {
	if err := os.MkdirAll(r.dir, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	lock, err := statefs.Lease(root, true)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	entries, err := r.load()
	if err != nil {
		return nil, err
	}
	entries = slices.Clone(entries)
	s := q.Server
	if err := validate(s); err != nil {
		return nil, err
	}
	i := r.match(entries, s)
	var previous entry
	if i >= 0 {
		previous = entries[i]
	}
	if previous.Revision != s.Revision || i < 0 && q.Action == "remove" {
		return nil, stale()
	}
	var added string
	if q.Action == "remove" {
		entries = slices.Delete(entries, i, i+1)
	} else {
		if q.Secret != "" && s.Transport == "stdio" && s.Env == "" {
			return nil, invalid("secret environment variable")
		}
		s.Status = ""
		s.Revision = rand.Text()
		e := entry{Server: s, Ref: previous.Ref}
		if s.Scope == "project" {
			e.Project = r.project
		}
		if q.ClearSecret {
			e.Ref = ""
		}
		if q.Secret != "" {
			added = "mcp-" + rand.Text()
			e.Ref = added
		} else if e.Ref != "" && (previous.Transport != s.Transport || previous.Target != s.Target || previous.Env != s.Env || !slices.Equal(previous.Args, s.Args)) {
			return nil, invalid("re-enter or clear credential for a changed destination")
		}
		e.HasSecret = e.Ref != ""
		if i >= 0 {
			entries[i] = e
		} else {
			entries = append(entries, e)
		}
	}
	body, err := json.Marshal(entries)
	if err == nil && (len(body) > settingsLimit || len(entries) > 512) {
		err = budget()
	}
	if err == nil {
		if added != "" {
			if err := r.vault.Set(ctx, added, "mcp", q.Secret); err != nil {
				return nil, err
			}
		}
		err = statefs.Replace(root, "servers.json", body)
		if err != nil && added != "" {
			// Publication may have succeeded before a directory sync failed.
			if observed, readErr := r.load(); readErr == nil && !slices.ContainsFunc(observed, func(e entry) bool { return e.Ref == added }) {
				err = errors.Join(err, r.vault.Set(context.WithoutCancel(ctx), added, "mcp", ""))
			}
		}
	}
	if err != nil {
		return nil, err
	}
	r.retire(previous.Revision)
	if previous.Ref != "" && (added != "" || q.ClearSecret || q.Action == "remove") {
		if err := r.vault.Set(ctx, previous.Ref, "mcp", ""); err != nil {
			return nil, err
		}
	}
	return r.list(entries), nil
}
