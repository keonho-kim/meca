// Purpose: Expose scoped evidence and optional shared notes inside Code Mode.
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

type History func(context.Context, string, string, int, board.Query) (string, error)
type Publish func(context.Context, int, string, string, string, int64) (tool.HistoryItem, error)

const historyHelp = "Reuse a supplied lookup for an exact earlier result. List recent posts or search titles, authors and tools. Read the selected entry in this script."
const savedResult = `SavedPage<{content:string; [key:string]:unknown}>`
const historyFields = `tool:string; title:string; target?:string; author:string; task?:number; status?:string; read(cursor?:string):` + savedResult

func historyTypes(shared bool) string {
	fields, write, filter := historyFields, "", ""
	if shared {
		fields += `; isReply?:boolean; reply(body:string, notify?:string):Promise<HistoryEntry>; replies(cursor?:string):HistoryList`
		write = `post(title:string,body:string,notify?:string):Promise<HistoryEntry>;`
		filter = "author?:string;"
	}
	return pageTypes + `declare const agent: {readonly name:string};
type HistoryEntry={` + fields + `};
type HistoryList=SavedPage<{items:HistoryEntry[]}>;
type HistoryFilter={` + filter + `cursor?:string};
declare const history: {
 list(options?:HistoryFilter|string):HistoryList;
 search(query:string,options?:HistoryFilter):HistoryList;
 read(ref:string,cursor?:string):` + savedResult + `;
 ` + write + `
};
`
}

const historySource = `
 const past=globalThis.__mecaHistory, publish=globalThis.__mecaPost;
 delete globalThis.__mecaHistory;
 delete globalThis.__mecaPost;
 attach(globalThis,"agent",{value:Object.freeze({name:agentName})});
 const list=(options={},query="",parent=0)=>{
  if(typeof options==="string")options={cursor:options};
  if(!options||typeof options!=="object"||Array.isArray(options)||typeof query!=="string"||
     Object.keys(options).some(k=>k!=="cursor" && !(publish && k==="author"))||
     (options.author!==undefined&&typeof options.author!=="string"))throw new ToolError("Use history.list() or history.search(query, options)");
  const {cursor="",author}=options;
  const page=parse(past("",cursor,stringify({query,author,parent})));
  for(const entry of page.items) bindEntry(entry);
  return withNext(page, next=>list({cursor:next,author},query,parent));
 };
 const post=async(title,body,notify,parent)=>bindEntry(parse(publish(title,body,notify,parent)));
 const bindEntry=entry=>{
   const {ref,title,author:writer}=entry;
   delete entry.ref;
   attach(entry,"read",{value:next=>read(ref,next)});
   if(publish){
    const id=Number(ref.slice("` + board.RefPrefix + `".length));
    attach(entry,"reply",{value:(body,notify=writer)=>post(title,body,notify,id)});
    attach(entry,"replies",{value:cursor=>list({cursor},"",id)});
   }
   return entry;
 };
 const read=(ref,cursor="")=>{
  if(typeof ref!=="string" || !ref || typeof cursor!=="string") throw new ToolError("Use entry.read() for a result or copy a supplied lookup");
  const saved=parse(past(ref,cursor,""));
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
 const historyAPI={list:options=>list(options),search:(query,options)=>list(options,query),read};
 if(publish)historyAPI.post=(title,body,notify="")=>post(title,body,notify,0);
 attach(globalThis,"history",{value:Object.freeze(historyAPI)});
`

func (p Publish) binding(ctx context.Context) func([]any) (any, error) {
	n := 0
	return func(args []any) (any, error) {
		if len(args) != 4 || n >= MaxCalls {
			return nil, fault.Errorf(diag.CodeInvalidBridge)
		}
		title, t := args[0].(string)
		body, b := args[1].(string)
		notify, a := args[2].(string)
		parent, i := args[3].(int)
		if !t || !b || !a || !i || parent < 0 || len(body) > MaxResultBytes || len(title) > MaxResultBytes || len(notify) > 64 || title == "" || body == "" {
			return nil, fault.Errorf(diag.BoardInvalidPost)
		}
		n++
		item, err := p(ctx, n, title, body, notify, int64(parent))
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(item)
		return string(encoded), err
	}
}

func (h History) binding(ctx context.Context, usage *tool.HistoryUsage) func([]any) (any, error) {
	remaining := MaxResultBytes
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
		if usage.Lists+usage.Reads > MaxCalls || remaining <= 0 {
			return nil, fault.Errorf(diag.CodeResourceLimit, "history")
		}
		var q board.Query
		data, ok := args[2].(string)
		if !ok || len(data) > MaxResultBytes || data != "" && json.Unmarshal([]byte(data), &q) != nil {
			return nil, fault.Errorf(diag.HistoryCursor)
		}
		body, err := h(ctx, ref, cursor, remaining, q)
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
