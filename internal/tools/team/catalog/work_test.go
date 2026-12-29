// Purpose: Keep work release, exact teammate names and native schemas aligned.
// Pattern: Public argument contract tests.
// Usage: Team scope release and named invitations.
// Related: internal/tools/team/catalog/catalog.go, internal/agent/tool/json_schema.go.
package catalog

import (
	"encoding/json"
	"testing"

	toolapi "github.com/keonho-kim/meca/internal/agent/tool"
)

func TestWorkReleaseAndNamedRestorationArguments(t *testing.T) {
	if _, err := Parse(toolapi.Call{Name: "set_work", Arguments: []byte(`{"summary":"Handing files to Hana","paths":[]}`)}); err != nil {
		t.Fatal(err)
	}
	invitation, err := Parse(toolapi.Call{Name: "add_team_member", Arguments: []byte(`{"domain":"api-review","message":"Review the API","member_name":"Hana"}`)})
	if err != nil || invitation.Domain != "api-review" {
		t.Fatal(err)
	}
	if _, err := Parse(toolapi.Call{Name: "add_team_member", Arguments: []byte(`{"message":"Review","member_name":"Hana"}`)}); err == nil {
		t.Fatal("missing invitation domain accepted")
	}
	definition, _ := definition("set_work")
	body, err := json.Marshal(definition.JSONSchema())
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct{ MinItems *int }
	}
	if err := json.Unmarshal(body, &schema); err != nil {
		t.Fatal(err)
	}
	if minItems := schema.Properties["paths"].MinItems; minItems == nil || *minItems != 0 {
		t.Fatal("provider schema rejects scope release")
	}
}

func TestAssignmentDependencies(t *testing.T) {
	for _, tc := range []struct {
		refs  string
		valid bool
	}{
		{`[]`, true}, {`[2,4]`, true}, {`[0]`, false}, {`["2"]`, false},
	} {
		_, err := Parse(toolapi.Call{Name: "set_work", Arguments: json.RawMessage(`{"summary":"Check","paths":[],"depends_on":` + tc.refs + `}`)})
		if (err == nil) != tc.valid {
			t.Fatalf("dependencies %s: %v", tc.refs, err)
		}
	}
}

func TestWorkDomainArgumentsShareProposalReferences(t *testing.T) {
	invite, err := Parse(toolapi.Call{Name: "add_team_member", Arguments: []byte(`{"domain":"api","work_ref":9,"message":"Review compatibility"}`)})
	if err != nil || invite.WorkRef != 9 {
		t.Fatalf("invite did not accept a public work reference: %+v %v", invite, err)
	}
	for _, body := range []string{
		`{"summary":"Review compatibility","paths":[],"domains":[{"domain":"api","work_ref":9},{"domain":"storage"}]}`,
		`{"summary":"Release work","paths":[],"domains":[]}`,
	} {
		declared, err := Parse(toolapi.Call{Name: "set_work", Arguments: []byte(body)})
		if err != nil || declared.Domains == nil {
			t.Fatalf("work declaration lost explicit domains: %+v %v", declared, err)
		}
	}
	if _, err := Parse(toolapi.Call{Name: "set_work", Arguments: []byte(`{"summary":"Review","paths":[],"domains":[{"work_ref":9}]}`)}); err == nil {
		t.Fatal("work domain without a shared key was accepted")
	}
	for _, exported := range Extend(nil) {
		if exported.Name != "set_work" {
			continue
		}
		for i, parameter := range exported.Parameters {
			if parameter.Name == "domains" {
				exported.Parameters[i].Fields[0].Name = "changed by consumer"
				original, _ := definition("set_work")
				if original.Parameters[i].Fields[0].Name != "domain" {
					t.Fatal("nested domain schema lost ownership")
				}
				return
			}
		}
	}
	t.Fatal("set_work did not advertise domains")
}
