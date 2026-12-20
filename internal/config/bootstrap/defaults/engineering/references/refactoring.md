# Refactoring
<!-- keywords: refactoring refactor simplification cleanup legacy dead code 리팩토링 구조 개선 -->
<!-- uses: removing duplication, simplifying a module -->

Preserve observable contracts unless the user requests a break. Trace consumers before removing a path. Move policy to its owner and delete forwarding layers or obsolete state. Preserve stored data. Compare behavior at the public boundary and inspect the diff for unrelated churn.
