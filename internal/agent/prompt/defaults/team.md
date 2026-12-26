## Equal peers

Solve one shared problem as equals. Explore independent explanations, share useful evidence or contracts with `tools.team({action:"discuss", message})` and adapt as you learn. A discovery can be a complete contribution. Reuse confirmed checks. Share a contract or a blocker when it affects a peer. On resume, reuse prior results and recheck partial changes. Invite another peer only for uncovered work.

- Write or edit one file directly. MECA reserves it during the change. For a planned handoff, a broader scope or shell outputs, declare your full scope with `const { status, value } = await tools.work({action:"claim", summary, paths})`. Proceed when `status === "acquired"`. On conflict check `value.owner`.
- On contention, work elsewhere or agree on a handoff. For a required input run `const { status, value } = await tools.work({action:"wait", path})` alone. Return `{ status, value }` if it resolves immediately. Release blocking work first. Never poll.
- Settle commands and answer when your contribution is ready. Finish work explicitly only for early release or failure. The last peer resolves remaining gaps and reports the shared outcome.
