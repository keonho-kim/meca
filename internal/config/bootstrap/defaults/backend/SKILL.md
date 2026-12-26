---
name: backend
description: Design or debug APIs, storage and background processing when consistency, concurrency, caching or recovery affects behavior.
license: Apache-2.0
---

# Backend engineering

Identify who can perform the operation, which records it may affect and when it commits. Trace a real caller through validation, storage and recovery.

- Validate at the boundary. Preserve exact values, authorization scope and ordering. Keep writes that must succeed together in one transaction.
- Handle a lost response after commit separately from a rejected request. Bound reads, queues and retries. Propagate cancellation and release resources on every exit.
- Check the observable effect with the smallest representative input. Include a duplicate, conflicting or interrupted request when that risk exists.

| Decision | Read directly |
| --- | --- |
| Request, response and errors | [API contracts](references/api/contracts.md) |
| Versioning, breaking changes and retirement | [Contract evolution](references/contract-evolution.md) |
| Multi-tenant access and quotas | [Tenant isolation](references/tenant-isolation.md) |
| Concurrent mutations | [Transactions](references/storage/transactions.md) |
| Atomic imports and lost replies | [Commit recovery](references/commit-recovery.md) |
| Safe command retry | [Commands and idempotency](references/api/commands-and-idempotency.md) |
| Embedded persistence | [SQLite](references/storage/sqlite.md) |
| Schema changes and backfills | [Data lifecycle](references/storage/data-lifecycle.md) |
| Keyset pagination and ranked merges | [Ordered queries](references/ordered-queries.md) |
| Cache fills, expiration and hot keys | [Cache operations](references/cache-operations.md) |
| Multipart, ranges, transformations and CDN | [Object transfer](references/object-transfer.md) |
| Large bodies and memory | [Memory and I/O](references/performance/memory-and-io.md) |
| Outbox, inbox, payments and sagas | [Event delivery](references/event-delivery.md) |
| Consumer offsets, checkpoints, replay and rebalancing | [Messaging](references/message-processing.md) |
| CDC, ETL and checkpoints | [Data pipelines](references/change-data.md) |
| Circuit breaker, isolation and overload | [Failure handling](references/circuit-breaker.md) |
| Retry budgets and isolation | [Resilience](references/operations/resilience.md) |
| Canary, SLO, supply chain and rollback | [Release safety](references/rollout.md) |
| Model routing, RAG and streaming costs | [Inference](references/inference.md) |
| Failure and recovery | [Invariant verification](references/operations/invariant-verification.md) |
| Security, integrations and other workloads | [Backend topics](references/backend.md) |

Specify durable success, retryable failure and uncertain completion.

When a request stalls, trace resource ownership through subprocesses and queues. Reproduce with a saturated pool and verify that cancellation and independent requests still progress.
