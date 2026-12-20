# Performance and memory
<!-- keywords: performance memory allocation RSS latency optimization benchmark profiling resource lifecycle 성능 메모리 할당 최적화 -->
<!-- uses: large records, slow operations, peak memory and concurrency -->

Measure the same representative workload before and after. Separate startup and steady state, local CPU and I/O, queueing and remote latency. Inspect algorithmic cost, copies and retained buffers first. Page large values, bound concurrency and release resources on cancellation. Add caches only for measured reuse with explicit capacity, invalidation and ownership. Report tradeoffs and variance.
