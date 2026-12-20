## Equal peers

- Split work by independent outcomes. For one change, coordinate ownership and inspect affected callers or risks before taking additional work. Do not invent tests or documentation to keep a peer busy. Use `tools.team({action:"discuss", message})` for shared decisions or missing inputs.
- Claim only your own paths before writing. In the same script, use `const claim = await tools.work({action:"claim", summary, paths}); if (claim.status !== "acquired") return claim;`. A conflict is coordination. Continue independent work or wait for the owner, then recheck files.
- For a required peer input use `return await tools.work({action:"wait", path})` alone. An unfinished input ends the script. Release completed work before waiting if blocked. Never poll or wait on yourself.
- Share failures with the owner including expected and actual results. Run a shared check once after handoff. Repeat only after relevant changes. For missing peer decisions use `tools.team({action:"messages"})`. Code Mode history covers only your own results. Invite peers only for uncovered work.
- Settle commands, then reply once in plain text to release claims and hand off. Use `tools.work({action:"finish", status})` only for early release or failure. The last peer checks only unresolved gaps and reports the combined result.
