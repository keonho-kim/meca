// Purpose: Project local skill links and read-only MCP discovery into searchable palette entries.
// Pattern: Cancellable metadata queries with typed destinations.
// Usage: ComposerPalette requests only the selected workspace and page.
// Related: webui/src/pages/workspace/model/settings/mcp.ts, webui/src/pages/workspace/ui/composer/composer-palette.tsx.

import { skillPath } from '@/pages/workspace/model/composer/skill-path';
import { type Server, serverList } from '@/pages/workspace/model/settings/mcp';
import { call } from '@/shared/api';
import type { CopyKey } from '@/shared/i18n';

type Endpoint = Pick<Server, 'name' | 'scope' | 'revision'>;
export const categories = {
  tools: 'mcpTools',
  resources: 'mcpResources',
  prompts: 'mcpPrompts',
} as const satisfies Record<string, CopyKey>;
type Category = keyof typeof categories;
export type Page =
  | { kind: 'skills'; cursor?: string }
  | { kind: 'skill'; id: string; name: string }
  | { kind: 'servers' }
  | { kind: 'server'; server: Endpoint }
  | { kind: 'collection'; server: Endpoint; category: Category; cursor?: string };

export type Destination =
  | Page
  | { kind: 'insert'; skill: string }
  | { kind: 'reference'; skill: string; path: string }
  | { kind: 'capability'; name: string; description: string; mention: string };

type Choice = { id: string; label: string; auxiliaryData?: string; to: Destination };
export type Section = { items: Choice[]; next?: Page };
type Translate = (key: CopyKey) => string;

type Node = { type: string; url?: string; value?: string; children?: readonly Node[] };
function linkLabel(node: Node): string {
  return node.value ?? node.children?.map(linkLabel).join('') ?? '';
}

// Only a document's own local links are candidates. File reads still go through the skill API.
async function skillReferences(id: string, body: string) {
  const { parseMarkdownAst } = await import('@astryxdesign/core/Markdown/parser');
  const links = new Map<string, Choice>();
  function visit(node: Node) {
    if (node.type === 'link' && node.url) {
      const path = skillPath(node.url);
      if (!path) return;
      if (!links.has(path))
        links.set(path, {
          id: `link-${links.size}`,
          label: linkLabel(node) || path,
          auxiliaryData: path,
          to: { kind: 'reference', skill: id, path },
        });
      return;
    }
    node.children?.forEach(visit);
  }
  visit(parseMarkdownAst(body));
  return [...links.values()];
}

function clean(value: unknown) {
  return typeof value === 'string' ? value.trim() : '';
}

function capabilities(page: Extract<Page, { kind: 'collection' }>, raw: string): Section {
  const { category, server } = page;
  const response = JSON.parse(raw);
  const rows: unknown = response?.[category];
  if (!Array.isArray(rows)) throw new Error('Invalid MCP list');
  const items: Choice[] = [];
  for (const row of rows) {
    const key = clean(category === 'resources' ? row?.uri : row?.name);
    if (!key || /[\r\n]/.test(key)) continue;
    const name = clean(row.title) || clean(row.name) || key;
    const description = clean(row.description);
    const mention = `MCP ${server.name} (${server.scope}) · ${category} · ${key}`;
    items.push({
      id: `entry-${items.length}`,
      label: name,
      auxiliaryData: name === key ? description.slice(0, 180) : key,
      to: { kind: 'capability', name, description, mention },
    });
  }
  const cursor = response.nextCursor;
  return {
    items,
    next:
      typeof cursor === 'string' && cursor && cursor !== page.cursor
        ? { ...page, cursor }
        : undefined,
  };
}

export async function readSection(
  workspace: string,
  page: Page,
  t: Translate,
  signal: AbortSignal
): Promise<Section> {
  switch (page.kind) {
    case 'skills': {
      const { skills } = await call(
        workspace,
        { listSkills: { cursor: page.cursor, limit: 32 } },
        signal
      );
      const items: Choice[] = [];
      for (const skill of skills.items ?? []) {
        if (!skill.id) continue;
        const name = skill.name || skill.id;
        items.push({
          id: `$${skill.id}`,
          label: `$${name}`,
          auxiliaryData: skill.description,
          to: { kind: 'skill', id: skill.id, name },
        });
      }
      return {
        items,
        next: skills.nextCursor ? { kind: 'skills', cursor: skills.nextCursor } : undefined,
      };
    }
    case 'skill': {
      const { skill } = await call(workspace, { getSkill: { id: page.id } }, signal);
      signal.throwIfAborted();
      const references = await skillReferences(page.id, skill.body ?? '');
      return {
        items: [
          {
            id: 'insert',
            label: t('insertSkill'),
            auxiliaryData: `$${page.name}`,
            to: { kind: 'insert', skill: page.id },
          },
          ...references,
        ],
      };
    }
    case 'servers': {
      const { mcp } = await call(workspace, { mcp: { action: 'list' } }, signal);
      const items: Choice[] = [];
      for (const { name, scope, revision, disabled, transport } of serverList(
        mcp.resultJson ?? '[]'
      )) {
        if (disabled || !revision) continue;
        const server = { name, scope, revision };
        items.push({
          id: revision,
          label: name,
          auxiliaryData: `${scope} · ${transport}`,
          to: { kind: 'server', server },
        });
      }
      return { items };
    }
    case 'server': {
      return {
        items: (Object.keys(categories) as Category[]).map((category) => ({
          id: category,
          label: t(categories[category]),
          auxiliaryData: `${category}/list`,
          to: { kind: 'collection', category, server: page.server },
        })),
      };
    }
    case 'collection': {
      const { mcp } = await call(
        workspace,
        {
          mcp: {
            ...page.server,
            action: `${page.category}/list`,
            paramsJson: JSON.stringify({ cursor: page.cursor }),
          },
        },
        signal
      );
      signal.throwIfAborted();
      return capabilities(page, mcp.resultJson ?? '{}');
    }
  }
}
