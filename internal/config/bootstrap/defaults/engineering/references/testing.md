# Functional testing
<!-- keywords: tests testing regression unit integration E2E smoke behavior verification 테스트 회귀 기능 검증 통합 단위테스트 -->
<!-- uses: choosing test scope, reproducing defects and checking user outcomes -->

Start with the observable behavior and the risk of breaking it. Use existing checks first. A working example, build or direct interaction may suffice for a one-off deliverable. Follow explicit project and user requirements.

Group tests by feature. Choose the simplest level that would catch the defect.

- Unit — exercise a public rule, calculation or transformation with deterministic inputs. Choose boundaries that change the outcome. Derive expectations from the contract.
- Integration — cross a real component boundary when the contract depends on it. Use a minimal disposable store when persistence, transactions or recovery are the risk.
- End to end — exercise an essential user journey through the real interface when lower levels cannot establish it. Use the existing runner. Check the outcome and consequential failure or recovery paths.

For a regression, extend the nearest useful test. Avoid duplicating assertions across levels, mirroring implementation, testing private helpers, incidental wording, timing or pixels. Preserve safety, concurrency and recovery coverage. Keep performance measurements and live services separate.

Check the exact public interface from the request, including paths and field names. For a temporary service, exercise a complete request in one process or command and stop the service on exit. Reuse its result until related inputs change. Distinguish a broken check from a product defect. Avoid duplicate projects, custom runners or generated test suites for routine checks. Report missing evidence honestly.
