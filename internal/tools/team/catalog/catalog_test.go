// Purpose: Verify public team commands and accepted collaboration arguments.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/tools/team/catalog.
// Related: internal/tools/team/catalog/catalog.go, internal/tools/team/executor.go, internal/tools/team/catalog/arguments.go.
package catalog

import (
	"strings"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestTeamCatalogKeepsPrivateDefinitionsIsolated(t *testing.T) {
	definitions := Definitions()
	original := definitions[0].Parameters[0].Description
	definitions[0].Parameters[0].Description = "changed by caller"
	if fresh := Definitions(); fresh[0].Parameters[0].Description != original {
		t.Fatal("request mutated the private schema")
	}
}

func TestDiscussionAndContractArguments(t *testing.T) {
	for _, call := range []toolapi.Call{
		{Name: "discuss", Arguments: []byte(`{"message":"The existing API uses 423.","reply_to":184,"mentions":["Hana"]}`)},
		{Name: "discuss", Arguments: []byte(`{"message":"I found an alternative implementation."}`)},
		{Name: "discuss", Arguments: []byte(`{"forward":88,"reply_to":120,"mentions":["Ren","Hana"]}`)},
		{Name: "finish_work", Arguments: []byte(`{"status":"ready"}`)},
		{Name: "wait", Arguments: []byte(`{"path":"api.go"}`)},
		{Name: "set_work", Arguments: []byte(`{"summary":"Implement login errors","paths":["src/auth"],"contract":"Locked accounts return 423","reply_to":185}`)},
	} {
		if _, err := Parse(call); err != nil {
			t.Fatalf("%s: %v", call.Name, err)
		}
	}
	for _, arguments := range []string{
		`{"forward":42}`, `{"forward":42,"mentions":[]}`, `{"forward":42,"message":"change","mentions":["Ren"]}`,
		`{"message":"Check this","reply_to":-1}`,
		`{"message":"Check this","reply_to":"184"}`,
		`{"message":"Check this","sender":"Hana"}`,
		`{"message":"Check this","mentions":["Hana",3]}`,
	} {
		if _, err := Parse(toolapi.Call{Name: "discuss", Arguments: []byte(arguments)}); err == nil {
			t.Fatal("invalid discussion accepted:", arguments)
		}
	}
}

func TestMessagesAcceptOnlyOneSelection(t *testing.T) {
	for _, args := range []string{`{"sequence":12,"index":true}`, `{"sequence":12,"cursor":"5"}`, `{"sequence":12,"thread":3}`, `{"thread":12,"index":true}`} {
		if _, err := Parse(toolapi.Call{Name: "read_team_messages", Arguments: []byte(args)}); err == nil {
			t.Fatal("ambiguous selection admitted", args)
		}
	}
}

func TestTeamCorrectsAllArgumentsBeforeClaim(t *testing.T) {
	_, err := Parse(toolapi.Call{Name: "set_work", Arguments: []byte(`{"summary":" ","paths":["ok",false],"domains":[{"domain":"ok"},{"work_ref":-1}],"depends_on":[1,0]}`)})
	if err == nil {
		t.Fatal("invalid claim accepted")
	}
	for _, path := range []string{"summary", "paths[2]", "domains[2].domain", "domains[2].work_ref", "depends_on[2]"} {
		if !strings.Contains(err.Error(), path) {
			t.Fatalf("missing %s in %v", path, err)
		}
	}
}
