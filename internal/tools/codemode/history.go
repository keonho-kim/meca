// Purpose: Read previous results by reference, without re-executing an operation.
// Pattern: Script-local host binding with the same cumulative output budget as a return.
// Usage: Program.Run creates a fresh binding before evaluating the submitted script.
// Related: internal/agent/run/code_history.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"context"
	"encoding/json"

	"github.com/keonho-kim/meca/internal/agent/board"
	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type History func(context.Context, string, string, int, board.Query) ([]byte, error)

const historyHelp = "Use " + resultBinding + `tools.history({action:"read", ref}) for past results. Destructure supplied saved_outputs expressions. Use only supplied refs or refs from value.entries of a history list. Never guess them.`
const historyAPI = `history(args:{action:"list";query?:string;author?:string;cursor?:string}):Promise<Page<Entries<HistoryEntry>,HistoryEntry>>;
history(args:{action:"read";ref:string;cursor?:string}):Promise<Page<SavedValue,string|DirectoryEntry,string>>;
`
const historySource = `
 attach(globalThis,"agent",{value:Object.freeze({name:agentName})});
 const historyCall=async (input, continuation=false)=>{
  if(!input || typeof input!=="object")throw new ToolError("Use tools.history({action,...})");
  const {action,query,author,ref,cursor="",source}=input;
  if(source==="messages" && action==="list" && groups.history && query===undefined && author===undefined && ref===undefined)
    return groups.history.list(input);
  if(source!==undefined || Object.keys(input).some(k=>!["action","query","author","ref","cursor"].includes(k))) throw new ToolError("Unknown history field");
  if(action==="list" && ref===undefined){
   const page=await past(continuation,"",cursor,stringify({query,author}));
   return continuation ? page : iterable(page,next=>historyCall({action,query,author,cursor:next},true));
  }
  if(action!=="read" || !ref || typeof ref!=="string" || query!==undefined || author!==undefined) throw new ToolError("Use list or read with a returned ref");
  const page=await past(continuation,ref,cursor,"");
  return continuation ? page : iterable(page, next=>historyCall({action,ref,cursor:next},true));
 };
`

func (h History) binding(ctx context.Context, usage *tool.HistoryUsage) func([]any) (any, error) {
	return func(args []any) (value any, err error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if h == nil || len(args) != 3 {
			return nil, fault.Errorf(diag.HistoryUnavailable)
		}
		ref, rok := args[0].(string)
		cursor, cok := args[1].(string)
		if !rok || !cok || len(ref) > 64 || len(cursor) > 96 {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		if ref == "" {
			usage.Lists++
		} else {
			usage.Reads++
		}
		defer func() {
			if err != nil {
				usage.Failed++
			}
		}()
		if usage.Lists+usage.Reads > MaxCalls {
			return nil, fault.Errorf(diag.CodeResourceLimit, "history")
		}
		var q board.Query
		data, ok := args[2].(string)
		if !ok || len(data) > MaxResultBytes || data != "" && json.Unmarshal([]byte(data), &q) != nil {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		body, err := h(ctx, ref, cursor, MaxResultBytes, q)
		if err != nil {
			return nil, err
		}
		if len(body) > MaxResultBytes {
			return nil, fault.Errorf(diag.CodeResourceLimit, "history")
		}

		usage.Bytes += len(body)
		return json.RawMessage(body), nil
	}
}
