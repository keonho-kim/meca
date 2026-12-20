# Skills

Put shared project rules in `AGENTS.md`. Use a skill for instructions that apply to particular kinds of work. Each skill has a `SKILL.md` entry point and can link to supporting files. Browse available skills with `!skills` or type `#` in the composer. Mention a skill explicitly to load its instructions before the first model decision.

## Bundled library

| Skill | Use it for |
| --- | --- |
| `#meca:engineering` | General coding, scripts, implementation, testing, performance, refactoring, dependencies and technical writing |
| `#meca:architecture` | System boundaries, algorithms, workflows and resilience |
| `#meca:backend` | APIs, data storage, consistency and error handling |
| `#meca:frontend` | Client state, browser behavior and interactions |
| `#meca:design` | Layout, typography, color and motion |
| `#meca:create-skill` | Writing skills and organizing references |

MECA presents a bounded list of callable skill IDs with short descriptions. Choose a skill when it can inform the next decision. Reuse loaded instructions and revisit the available guides when evidence, scope or responsibilities change. After compaction, MECA keeps loaded guidance and can restore a discarded preview when space allows. Each Team peer and Swarm child has its own context.

Calling `tools.skill({action:"load", id})` reads the selected guide only. Follow relative links as needed with `tools.skill({action:"read", id, path})`, or find additional guides with `tools.skill({action:"search", query})`. Standard metadata does not trigger automatic loads.

Use [local reference search](cli.md#development-reference-search) for a technique such as a circuit breaker or infinite scrolling. In the WebUI, [open the command palette](usage.md#webui-commands-and-settings) to preview linked references and insert the selected path into a draft.

## Keyword search

Search reads the current skills on demand. It ranks up to five matches from `SKILL.md` and Markdown files under each accessible skill, including external references without special headers. Manual-only skills require an explicit mention. Search excludes hidden directories, linked resources and files larger than 256 KiB.

Use short keywords in the document language. Matching ignores case and recognizes English word forms. Titles, headings, file names and skill descriptions carry more weight than ordinary text. Search does not translate queries. Open the matching document for full instructions. No background scan, index rebuild or restart is needed after installing or editing a skill.

## Discovery locations

| Priority | Path |
| --- | --- |
| 1 | `<project_root>/.agents/skills/<name>/SKILL.md` |
| 2 | `~/.meca/skills/<name>/SKILL.md` |
| 3 | `~/.agents/skills/<name>/SKILL.md` |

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

Add `references/checklist.md` alongside the entry point, then try `#review Review the current changes.` Use `!skills` to check loading errors.

Names use lowercase letters, digits and single internal hyphens, up to 64 characters. Write a description of when the skill applies. MECA also respects existing manual-only invocation policies. Such skills require an explicit mention.

Skills guide the agent within its existing access. Review scripts and instructions before using skills from third parties. [Tool execution](codemode.md#execution-boundaries)
