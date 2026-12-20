// Purpose: Expose read-only access to past tool results without adding native actions.
// Pattern: Script-local host binding with the same cumulative output budget as a return.
// Usage: runtime.install creates a fresh binding before evaluating the submitted script.
// Related: internal/agent/run/code_history.go, internal/tools/codemode/bridge.go.
package codemode

import (
	"context"

	"github.com/keonho-kim/meca/internal/agent/tool"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

type History func(context.Context, string, string, int) (string, error)

const historyHelp = "Find previous operations newest first. Use entry.read() for the saved data or failure details. Use live tools for current state."
const savedResult = `SavedPage<{content:string; [key:string]:unknown}>`
const historyItem = `{tool:string; target?:string; status?:"failed"|"interrupted"|"rejected"; read(cursor?:string):` + savedResult + `}`
const historyTypes = pageTypes + `declare const history: {
 list(cursor?:string): SavedPage<{items:` + historyItem + `[]}>;
 /** Reopen a specific result using a supplied recovery expression. */
 read(ref:string,cursor?:string): ` + savedResult + `;
};
`

const historySource = `
 const past=globalThis.__mecaHistory;
 delete globalThis.__mecaHistory;
 const list=(cursor="")=>{
  if(typeof cursor!=="string") throw new ToolError("Pass next_cursor to history.list()");
  const page=parse(past("",cursor));
  for(const entry of page.items){
   const ref=entry.ref;
   delete entry.ref;
   attach(entry,"read",{value:next=>read(ref,next)});
  }
  return withNext(page,list);
 };
 const read=(ref,cursor="")=>{
  if(typeof ref!=="string" || !ref || typeof cursor!=="string") throw new ToolError("Use entry.read() on a history.list().items entry");
  const saved=parse(past(ref,cursor));
  const value=saved.result;
  const page=saved.page ?? (value && typeof value==="object" && !Array.isArray(value) ? value : {});
  if(!saved.page){
   if(typeof page.content!=="string"){
    if(page===value && !Object.hasOwn(page,"content")) attach(page,"content",{get:()=>stringify(value)});
    else page.content=typeof value==="string"?value:stringify(value);
   }
   page.next_cursor="";
  }
  return withNext(page, next=>read(ref,next));
 };
 Object.defineProperty(globalThis,"history",{value:Object.freeze({list,read})});
`

func (h History) binding(ctx context.Context, usage *tool.HistoryUsage) func([]any) (any, error) {
	remaining := MaxResultBytes
	return func(args []any) (value any, err error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if h == nil || len(args) != 2 {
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
		if usage.Lists+usage.Reads > MaxCalls || remaining <= 0 {
			return nil, fault.Errorf(diag.CodeResourceLimit, "history")
		}
		body, err := h(ctx, ref, cursor, remaining)
		if err != nil {
			return nil, err
		}
		remaining -= len(body)
		if remaining < 0 {
			return nil, fault.Errorf(diag.CodeResourceLimit, "history")
		}

		usage.Bytes += len(body)
		return body, nil
	}
}
