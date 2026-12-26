---
name: frontend
description: Implement and troubleshoot browser interactions, client state, rendering and accessibility across loading, failure and recovery.
license: Apache-2.0
---

# Frontend engineering

Follow a real user action through input, local state, the request, the rendered result and recovery. Inspect the existing framework, component contracts and state owners first.

- Keep authoritative data separate from unsaved edits.
- Prefer native controls and the project's accessible components. Give each interactive element an accessible name. Preserve keyboard operation, focus and input through pending, error and retry states.
- Cancel obsolete work and reject stale results. Release listeners, observers, timers and object URLs when their owner changes or closes.
- Check the changed user flow with relevant input methods and representative widths. Reuse existing checks. Use the managed browser when available, or report unverified interactions. Avoid building a separate browser harness.

| Decision | Read directly |
| --- | --- |
| Feature dependencies and component APIs | [Features](references/features.md) |
| Atomic Design and component composition | [Atomic design](references/atomic-design.md) |
| Filtering, selection and submission | [Interaction patterns](references/interaction-patterns.md) |
| CSR, SSR, SSG, streaming and hydration | [Rendering](references/rendering.md) |
| State, request identity, streaming and cleanup | [Client state](references/client-state.md) |
| Query keys, optimistic updates and cross-tab drafts | [Cache](references/cache.md) |
| HTTP caching, service workers and offline use | [Delivery cache](references/http-cache.md) |
| Incremental decoding and adaptive delivery | [Streaming](references/stream-consumption.md) |
| WebSocket, SSE and reconnect | [Real-time messages](references/realtime.md) |
| Windowing and scroll restoration | [Collections](references/windowed-collections.md) |
| Generated text and long Markdown | [AI streaming](references/ai-stream.md) |
| INP, LCP, CLS, long tasks and navigation | [Performance](references/performance.md) |
| XSS, CSP, cookies, files and clipboard | [Content safety](references/content-safety.md) |
| Input, focus and dismissal | [Interaction contracts](references/ui/interaction-contracts.md) |
| Forms and validation | [Forms](references/ui/components/forms.md) |
| Modal focus and return | [Dialogs](references/ui/components/dialogs-and-drawers.md) |
| Commands and shortcuts | [Command palettes](references/ui/components/command-palette.md) |
| Drag, move or reorder | [Drag and drop](references/ui/interactions/drag-and-drop.md) |
| Loading and pending work | [Progress](references/ui/loading-and-progress.md) |
| Other controls | [Component choices](references/ui/components/index.md) |

Verify the state transitions that connect user actions to service responses.

Keep selections and scroll positions keyed to stable entities. Test reconnection and out-of-order updates at the state boundary before adding browser scenarios.
