# Design principles
<!-- keywords: simplicity KISS DRY YAGNI SOLID cohesion coupling 설계 원칙 단순성 책임 분리 -->
<!-- uses: choosing boundaries, reducing complexity -->

Trace one input to the observable result. Put decisions with the state they govern. Separate policy from I/O at the boundary that actually varies. Prefer plain functions and explicit errors. Introduce an interface for a concrete consumer or substitution. Remove duplicate policy without merging unrelated behavior.
