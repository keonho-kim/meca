// Purpose: Parse public server metadata and define selectable MCP methods.
// Pattern: Settings data boundary.
// Usage: MCPSettings consumes query results and validates imported definitions.
// Related: api/meca/v1/control.proto, webui/src/pages/workspace/ui/settings/mcp-settings.tsx.
export type Server = {
  name: string;
  scope: string;
  transport: string;
  target: string;
  revision?: string;
  env?: string;
  args?: string[];
  disabled?: boolean;
  status?: string;
  hasSecret?: boolean;
  sampling?: boolean;
  roots?: boolean;
};
export const blank: Server = { name: '', scope: 'project', target: '', transport: 'http' };
export type ArgumentRow = { id: number; value: string };
export type ArgumentsDraft = ArgumentRow[] | string;
const encoder = new TextEncoder();
const maxArgumentBytes = 4096;
export const argumentLimit = 64;

export function validArgument(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    value.length <= maxArgumentBytes &&
    !value.includes('\0') &&
    // A UTF-16 code unit contributes at most three UTF-8 bytes.
    (value.length * 3 <= maxArgumentBytes || encoder.encode(value).length <= maxArgumentBytes)
  );
}

export function argumentRows(values: string[]): ArgumentRow[] {
  return values.map((value, id) => ({ id, value }));
}

export const needsMultiline = (values: string[]) => values.some((value) => /[\r\n]/.test(value));
export function argumentDraft(values: string[] = []): ArgumentsDraft {
  return values.length > 6 || needsMultiline(values)
    ? JSON.stringify(values, null, 2)
    : argumentRows(values);
}

export function argumentValues(draft: ArgumentsDraft): string[] | undefined {
  try {
    const values: unknown =
      typeof draft === 'string' ? JSON.parse(draft) : draft.map((row) => row.value);
    if (Array.isArray(values) && values.length <= argumentLimit && values.every(validArgument))
      return values;
  } catch {
    // Bulk text stays editable while JSON is incomplete.
  }
  return undefined;
}

export function inspector(raw: string) {
  const data = JSON.parse(raw);
  if (!Array.isArray(data?.methods) || !data.methods.every((m: unknown) => typeof m === 'string')) {
    throw new Error('Invalid MCP methods');
  }
  return { servers: parseServers(data.servers), methods: data.methods as string[] };
}

export function serverList(raw: string) {
  return parseServers(JSON.parse(raw));
}
function parseServers(rows: unknown) {
  if (!Array.isArray(rows)) throw new Error('Invalid MCP server list');
  for (const item of rows) {
    if (!item || typeof item !== 'object') throw new Error('Invalid MCP server');
    const row = item as Server;
    if (
      typeof row.name !== 'string' ||
      typeof row.target !== 'string' ||
      (row.args !== undefined &&
        (!Array.isArray(row.args) ||
          row.args.length > argumentLimit ||
          !row.args.every(validArgument))) ||
      !['stdio', 'http'].includes(row.transport) ||
      !['global', 'project'].includes(row.scope)
    )
      throw new Error('Invalid MCP server');
  }
  return rows as Server[];
}

// JSON is already validated by the host. Slice the original UTF-16 text
// without rounding numeric literals or cutting a surrogate pair.
export function resultPage(raw: string, page: number) {
  const size = 16384;
  function boundary(index: number) {
    const offset = index * size;
    const code = raw.charCodeAt(offset);
    return code >= 0xdc00 && code <= 0xdfff ? offset - 1 : offset;
  }
  return {
    text: raw.slice(boundary(page), boundary(page + 1)),
    count: Math.ceil(raw.length / size),
  };
}
