---
name: engineering
description: Implement features, debug failures, choose functional, unit, integration or E2E tests and measure performance in code and scripts.
license: Apache-2.0
---

# Engineering

Choose the simplest safe design that meets the request. Give each responsibility one owner. Preserve literal requirements. Define success from the requested behavior. Reuse existing evidence. Keep tests by feature and cover each risk at the lowest reliable level. Stop when the behavior is demonstrated.

Choose a reference for the current decision. Follow another link if new evidence changes what you need.

- Design — [principles](references/principles.md), [dependencies](references/dependencies.md)
- Code — [implementation](references/implementation.md), [refactoring](references/refactoring.md)
- Choose test scope — [functional, unit, integration and E2E tests](references/testing.md), [performance](references/performance.md)
- Explain — [documentation](references/documentation.md)

Keep one observable check per risk. Use a unit test for isolated logic, an integration test for a boundary and a browser journey only for behavior that needs it. Reuse a peer’s result when its inputs still match. Recheck the affected path after a relevant change.

## File changes

Group code by responsibility. Keep a single file when the task requires it. Generate repeated sections from local data. Use a focused read, then one exact edit or several ordered line hunks in one patch. For a long document, append complete sections at natural boundaries. Check the actual tail on resumption, including whitespace. Never repeat a committed section just because its acknowledgement was interrupted.
