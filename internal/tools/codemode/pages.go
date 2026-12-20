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

// Carry required identity fields, positional targets and optional page size.
// Initial selectors, search queries and URLs are already bound to the cursor.
func continuationFields(d *tool.Definition, f binding) []string {
	if !paged(d) {
		return nil
	}
	fields := []string{}
	for i, p := range d.Parameters {
		if p.Name != "cursor" && (p.Required || i < f.positional || p.Name == "limit") {
			fields = append(fields, p.Name)
		}
	}
	return fields
}

func writeReturnType(out catalogWriter, d *tool.Definition) {
	if paged(d) {
		out.WriteString("Page<" + d.ResultType + ">")
		return
	}
	out.WriteString(d.ResultType)
}

const pageTypes = `type Page<T> = T & {next_cursor:string; next():Promise<Page<T>>};
type SavedPage<T> = T & {next_cursor:string; next():SavedPage<T>};
`

const pageSource = `
 const attach=Object.defineProperty;
 const withNext=(page,resume)=>{
  if(!page || typeof page!=="object") return page;
  const cursor=page.next_cursor;
  return attach(page,"next",{value:()=>{
   if(!cursor) throw new ToolError("No more pages");
   return resume(cursor);
  }});
 };
`
