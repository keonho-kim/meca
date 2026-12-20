---
name: create-skill
description: Create, revise or validate an Agent Skill when a reusable workflow needs clear selection criteria and focused supporting files.
---

# Create an Agent Skill

Inspect the user's workflow, existing skill and requested destination. Define when the skill applies and what successful use produces. Reuse a suitable installed skill before creating another. Preserve unrelated content and user edits.

## Define the entrypoint

- Use the requested destination. Otherwise create `<project_root>/.agents/skills/<name>/SKILL.md`. MECA also discovers personal skills in `~/.meca/skills/` and shared skills in `~/.agents/skills/`.
- Follow the [Agent Skills specification](https://agentskills.io/specification). Start UTF-8 Markdown immediately with YAML frontmatter between `---` lines.
- `name` is required: 1–64 lowercase ASCII letters, digits or hyphens, matching the directory. Reject leading, trailing or consecutive hyphens.
- `description` is required and at most 1024 characters. Explain the capability and concrete requests that should select it. Selection uses metadata before the body is read.
- Optional `compatibility` describes actual requirements in at most 500 characters. Preserve relevant `license` and string-valued `metadata`. Omit unused fields. MECA ignores experimental `allowed-tools` as an execution policy.
- Quote YAML containing special syntax such as `: ` or `#`. Reject duplicate keys and placeholders.

```markdown
---
name: review-changes
description: Review source changes for incorrect behavior and failure handling when the user requests a code review.
---
# Review changes

Read the diff and affected callers. Trace the changed behavior and relevant failure paths.
Report actionable defects with file locations, observed consequences and supporting evidence.
```

## Keep instructions selective

- State the outcome, decision criteria, relevant constraints, tools and verification. Omit general advice, copied policies, hardcoded machine paths and examples that add no decision value. Guidance does not authorize extra effects or work.
- Keep shared instructions in SKILL.md and conditional detail in linked references. Prefer direct links with a clear reason to read them. Reassess needed references when the task changes or evidence exposes a gap, reusing guidance already in context.
- Use `references/` for focused guidance, `scripts/` for useful repeatable operations and `assets/` for deliverable inputs. These are roles, not required directories. Avoid empty folders, duplicate README files and unused scripts. Keep credentials and live state out of the skill.
- Explain script inputs, dependencies, effects and cleanup. Reading a script does not execute it. Add functional checks only for meaningful gaps and inspect changed commands with disposable inputs.

## Validate the skill

Check the frontmatter against the specification. Resolve links relative to their document and verify that referenced files travel with the skill. Try a representative request and an unrelated one. Confirm the instructions produce the intended outcome and stay out of unrelated work.
