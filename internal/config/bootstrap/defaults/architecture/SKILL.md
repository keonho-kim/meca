---
name: architecture
description: Compare system boundaries, algorithms and trade-offs when workload, ownership, scaling or failure recovery shapes a design.
license: Apache-2.0
---

# Software architecture

Start with one concrete input and follow it to the result. Identify the owner of each decision, mutable state and external effect. Translate product examples into constraints on delivery, order, scale and recovery.

- Inspect the caller and current contract. State what must survive a failure or retry and where a result becomes final.
- Keep stable rules with their owner. Split responsibilities when their reasons to change differ. Add an interface only at a real boundary or for a second implementation.
- Compare the simplest viable alternatives on the same workload. Avoid speculative layers and silent conversions.
- Verify one complete path and the failure that could violate its contract. Reuse existing checks. Add a focused functional test only for a meaningful gap.

| Decision | Read directly |
| --- | --- |
| Stack, deployment and technology choices | [Foundation](references/foundation.md) |
| Module ownership, failure boundaries, replacement | [Trace a change](references/boundaries.md) |
| Modular monolith, DDD, layers, ports and vertical slices | [Module design](references/module-design.md) |
| Composition or changing behavior | [Patterns](references/patterns.md) |
| Refactoring, service extraction and rollout decisions | [Evolution](references/evolution.md) |
| Lookup, scheduling, data structures or performance | [Algorithms](references/algorithms.md) |
| Caching and computational cost | [Cache strategy](references/caching.md), [algorithm costs](references/algorithms/costs.md) |
| In-process workers, actors and backpressure | [Execution](references/execution.md) |
| Transfer, segmentation and backpressure | [Streaming](references/streaming.md) |
| Message queues, pub/sub and delivery guarantees | [Messaging](references/messaging.md) |
| Event boundaries and coordination | [Event-driven systems](references/event-driven.md) |
| Push, pull, aggregation and ranking | [Fan-out](references/fan-out.md) |
| Offline sync and concurrent edits | [Local-first](references/local-first.md) |
| Agent context, tool effects and team coordination | [Agent runtime](references/agent-runtime.md) |
| Shared work and handoffs | [Team workflow](references/team-workflow.md) |
| Recovery and verification | [Serviceability](references/serviceability.md) |
| Optional workflow examples | [Application examples](references/applications.md) |

Reassess the domain when a decision crosses into persistence, client behavior or visual design.

For long-running work, separate durable outcomes from live projections. Identify the owner of each lease and the point where a retry becomes safe. Measure retained state after repeated operations.
