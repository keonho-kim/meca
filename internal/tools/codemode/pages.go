// Purpose: Derive page continuations from the native argument contract.
// Pattern: A per-result method with no cursor registry or retained page data.
// Usage: The runtime and TS declarations share the same eligibility check.
// Related: internal/tools/codemode/bridge.go, internal/tools/codemode/history.go.
package codemode

import "github.com/keonho-kim/meca/internal/agent/tool"

func paged(d *tool.Definition) bool {
	if d.Native {
		for _, p := range d.Parameters {
			if p.Name == "cursor" {
				return true
			}
		}
	}
	return false
}

// Carry identity fields, optional paths, page size and message scope.
// Initial selectors, search queries and URLs are already bound to the cursor.
func continuationFields(d *tool.Definition) []string {
	if !paged(d) {
		return nil
	}
	fields := []string{}
	for _, p := range d.Parameters {
		if p.Name != "cursor" && (p.Required || p.Name == "path" || p.Name == "limit" || p.Name == "index" || p.Name == "thread") {
			fields = append(fields, p.Name)
		}
	}
	return fields
}

func writeReturnType(out catalogWriter, d *tool.Definition) {
	if d.ResultType == "" {
		out.WriteString("ToolResult<Record<string,unknown>>")
		return
	}
	out.WriteString(d.ResultType)
}

const resultTypes = `type ToolResult<V extends object,S extends string="ok">={status:S;value:V};
type Entries<T>={entries:T[]};
type TextValue={text:string};
`

func (r Role) resultTypes() string {
	if !r.hasHistory() {
		return resultTypes
	}
	return resultTypes + pageTypes + historyTypes
}

const pageTypes = `type Page<V extends object,I,S extends string="ok">={status:S;value:V & {truncated:boolean;nextCursor:string}} & AsyncIterable<I>;
type DirectoryEntry={name:string;directory:boolean};
`
const historyTypes = `type HistoryEntry={ref:string;tool:string;action?:string;title?:string;target?:string;author?:string;task?:number;status?:string;isReply?:boolean};
type SavedValue={text?:string;entries?:unknown[];path?:string;changed?:boolean;lineCount?:number;characters?:number;stdout?:string;stderr?:string;state?:string;exitCode?:number;[key:string]:unknown};
`

// Native and saved pages use the same lazy iterator. A resumed page is raw
// data, so it need not retain another iterator or chain of previous replies.
const pageSource = `
 const attach = Object.defineProperty;
 const iterator = Symbol.asyncIterator;
 const iterable = (first, resume) => {
  if (!first || typeof first !== "object") return first;
  const data = first.value;
  const cursor = data.nextCursor || "";
  attach(data, "truncated", {value:!!cursor || !!data.truncated, enumerable:!!cursor || !!data.truncated});
  attach(data, "nextCursor", {value:cursor, enumerable:!!cursor});
  return attach(first, iterator, {value:async function* () {
   const list = Array.isArray(this.value.entries);
   let page = this, next = cursor, parts = [];
   for (;;) {
    if (page.status === "changed") throw new ToolError("Source changed during iteration. Read it again.");
    if (list) {
     for (const item of page.value.entries) yield item;
    } else {
     const text = page.value.text ?? "";
     let start = 0, end;
     while ((end = text.indexOf("\n",start)) >= 0) {
      let line = text.slice(start,end);
      if (parts.length) {
       parts.push(line);
       line = parts.join("");
       parts = [];
      }
      yield line.endsWith("\r") ? line.slice(0,-1) : line;
      start = end+1;
     }
     if (start < text.length) parts.push(text.slice(start));
    }
    if (!next) break;
    page = await resume(next);
    next = page.value.nextCursor;
   }
   if (parts.length) yield parts.join("");
  }});
 };
`
