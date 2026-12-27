# Skills

Put shared project rules in `AGENTS.md`. Use a skill for instructions that apply to particular kinds of work. Each skill has a `SKILL.md` entry point and can link to supporting files. Browse available skills with `!skills` or type `$` in the composer. Mention a skill explicitly to load its instructions before the next model decision. Use `$review` or qualify the source with `$project:review`. Use backticks for literal shell variables and single-quote shell prompts such as `meca -p '$review Check this change'`. A hash sign remains ordinary text.

## Bundled library

| Skill | Use it for |
| --- | --- |
| `$meca:engineering` | General coding, scripts, implementation, testing, performance, refactoring, dependencies and technical writing |
| `$meca:architecture` | System boundaries, algorithms, workflows and resilience |
| `$meca:backend` | APIs, data storage, consistency and error handling |
| `$meca:frontend` | Client state, browser behavior and interactions |
| `$meca:design` | Layout, typography, color and motion |
| `$meca:create-skill` | Writing skills and organizing references |

## Using a skill

A guide enters the active conversation when it is loaded. A later load keeps earlier context in order. Revisit discovery as the work changes and reuse guidance that is still valid.

Single and Team sessions start with a short preview of skill IDs and descriptions. Swarm workers, including delegated teams, share a compact preview of IDs. Each worker can search the full catalog for relevant guidance as the task changes or a check reveals a gap. A search finds candidates without loading their instructions into anyone’s context.

```typescript
const { status, value } = await tools.skill({action: "search", query: "circuit breaker"});
return { status, matches: value.entries };
```

| Action | Script result | Effect on context |
| --- | --- | --- |
| `search` | `value.entries` | Finds guides and reference files. |
| `load` | `value.id` and `value.name` | Activates the guide for the current request. Its instructions reach the next model decision. |
| `read` | `value.text` for a text reference | Reads a file on demand. Keep the relevant facts in your answer or read it again later. |

Loading the same revision again keeps a single active copy. Loading an updated guide replaces the previous revision. Compaction preserves active guides. Reference pages follow ordinary tool history and can leave the context.

```typescript
const { status, value } = await tools.skill({action: "load", id: "project:review"});
return { status, id: value.id, name: value.name };
```

Resolve links relative to the guide with `action:"read"`. For the review skill below, follow the link when you need its checklist.

```typescript
const { value } = await tools.skill({
  action: "read", id: "project:review", path: "references/checklist.md"
});
return value.text;
```

Outside a conversation, try `meca develop --skill frontend "infinite scroll"` for [local reference search](cli.md#development-reference-search). In the WebUI, [open the command palette](usage.md#webui-commands-and-settings) to preview linked references and insert the selected path into a draft.

## Keyword search

Search reads the current skills on demand. It ranks up to five matches from `SKILL.md` and Markdown files under each accessible skill, including external references without special headers. Manual-only skills require an explicit mention. Search excludes hidden directories, linked resources and files larger than 256 KiB.

Use short keywords in the document language. Matching ignores case and recognizes English word forms. Titles, headings, file names and skill descriptions carry more weight than ordinary text. Search does not translate queries. Open the matching document for full instructions. No background scan, index rebuild or restart is needed after installing or editing a skill.

## Discovery locations

| Priority | Skill ID | Path |
| --- | --- | --- |
| 1 | `project:review` | `<project_root>/.agents/skills/<name>/SKILL.md` |
| 2 | `meca:review` | `~/.meca/skills/<name>/SKILL.md` |
| 3 | `shared:review` | `~/.agents/skills/<name>/SKILL.md` |

For a shared project convention, add a project skill. Keep personal skills separate from the bundled directories that installation and upgrade refresh.

## Adding skills

Create `.agents/skills/review/SKILL.md` under the project root. Use the directory name as the skill name.

```markdown
---
name: review
description: Review changed code for correctness and failure handling.
---
- Identify the purpose and callers, then read the [review checklist](references/checklist.md).
- Report observed results separately from unverified behavior.
```

Add `references/checklist.md` alongside the entry point, then try `$review Review the current changes.` Use `!skills` to check loading errors.

Names use lowercase letters, digits and single internal hyphens, up to 64 characters. Write a description of when the skill applies. MECA also respects existing manual-only invocation policies. Such skills require an explicit mention.

Skills guide the agent within its existing access. Review scripts and instructions before using skills from third parties. [Tool execution](codemode.md#execution-boundaries)
