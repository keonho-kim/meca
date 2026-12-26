// Purpose: Open one Team message or page a public transcript without exposing attachments.
// Pattern: Scripted Code Mode exchange with model-visible public projection.
// Usage: go test ./internal/tools/team -run TestTeamMessages
// Related: internal/tools/team/coordination.go, internal/tools/codemode/pages.go.
package team

import (
	"bytes"
	"context"
	"testing"

	"github.com/keonho-kim/meca/internal/agent/channel"
	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/agent/record"
	"github.com/keonho-kim/meca/internal/agent/team/source"
	"github.com/keonho-kim/meca/internal/agent/tool"
	"github.com/keonho-kim/meca/internal/tools/codemode"
	"github.com/keonho-kim/meca/internal/tools/team/catalog"
)

func TestTeamMessages(t *testing.T) {
	script := codemode.Program{Code: `
        const {value}=await tools.team({action:"messages"});
        const {value: original}=await tools.team({action:"messages",sequence:value.entries[0].replyTo!});
        const log=[];
        for await (const m of await tools.team({action:"messages",thread:4})) log.push(m.text);
        const {value: roster}=await tools.team({action:"members"});
        const peer=roster.entries.find(m=>m.state==="working")!;
        const {value: sent}=await tools.team({action:"discuss",forward:value.entries[0].sequence,to:peer.name,replyTo:4});
        const {value: timeline}=await tools.team({action:"messages",index:true});
        const last=timeline.entries.at(-1)!;
        return [original.entries[0].from,value.entries[0].work?.domains?.[0]?.workRef,...log,sent.sequence,last.forward,last.forwardAuthor];`}
	first := channel.Message{Sequence: 4, From: "user", Text: "question", Images: []media.Image{{Path: "personal.png", Data: []byte{42}}}}
	reply := channel.Message{Sequence: 7, From: "Hana", Text: "answer", Note: &record.TeamNote{ReplyTo: 4,
		Work: &record.TeamWork{Revision: 16, Domains: []source.WorkDomain{{Domain: "api", WorkRef: 5}}},
	}}
	result, err := script.Run(t.Context(), catalog.Definitions(), func(_ context.Context, calls []codemode.Call, deliver codemode.Deliver) error {
		for len(calls) > 0 {
			c := calls[0]
			selected, err := catalog.Parse(tool.Call{Name: c.Name, Arguments: c.Arguments})
			if err != nil {
				return err
			}
			var raw []byte
			switch {
			case c.Name == "list_team_members":
				raw = []byte(`{"items":[{"member_name":"Hana","state":"complete"},{"member_name":"Ren","state":"working"}]}`)
			case c.Name == "discuss":
				if selected.Forward != 7 || selected.ReplyTo != 4 || len(selected.Mentions) != 1 || selected.Mentions[0] != "Ren" {
					t.Fatal("forward target mismatched", selected)
				}
				raw = []byte(`{"sequence":8}`)
			default:
				row, next := reply, ""
				switch {
				case selected.Index:
					row = channel.Message{Sequence: 8, From: "Meera", Text: "forward", Note: &record.TeamNote{Forward: 7, ForwardAuthor: "Hana"}}
				case selected.Sequence == 4:
					row = first
				case selected.Thread == 4 && selected.Cursor == "":
					row, next = first, "4"
				case selected.Thread == 4 && selected.Cursor == "4", selected.Thread == 0 && selected.Cursor == "":
				default:
					t.Fatalf("bad selection %s", c.Arguments)
				}
				page, err := messagePage([]channel.Message{row}, next)
				if err != nil {
					return err
				}
				if bytes.Contains(page.Content, []byte("images")) || bytes.Contains(page.Content, []byte("revision")) {
					t.Fatal("attachment or private tracking entered the transcript")
				}
				raw = page.Content
			}
			value, err := codemode.ModelOutput(c.Name, raw)
			if err != nil {
				return err
			}
			calls, err = deliver(c.ID, codemode.Reply{Value: value})
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || string(result.Value) != `["user",5,"question","answer",8,7,"Hana"]` {
		t.Fatal(string(result.Value), err)
	}
}
