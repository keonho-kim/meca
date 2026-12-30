# Security reporting

Report vulnerabilities privately. Keep reproduction details, credentials and private data out of public issues.

## Private reports

Use **Report a vulnerability** in the repository's [Security Advisories](https://github.com/keonho-kim/meca/security/advisories) when available. Otherwise, request a private contact through [Issues](https://github.com/keonho-kim/meca/issues) without disclosing the vulnerability.

Include the release tag or source commit, operating system, affected interface and minimal steps to reproduce the issue. Replace real keys, tokens, conversations and project data with sanitized examples. Use the [contribution policy](./CONTRIBUTING.md) for ordinary bugs.

## Security boundaries

MECA runs tools without a per-operation approval prompt. The project directory does not sandbox local commands. Give access only to trusted users and applications. A disconnect leaves accepted server tasks running. [Cancel the task](server.md#request-state-and-restoration) and inspect any partial changes before retrying.

### Protect the host

Run MECA under the account that should own its file, terminal and desktop actions. Prefer a separate account or an isolated machine for untrusted repositories. Keep the default loopback listener for local work. If a server credential is disclosed, stop the server, restart it to issue a fresh token and review accepted tasks and host changes. Browser logout ends that browser session only.

MECA registers supported provider environment keys and GitHub download tokens with the same mask used for runtime diagnostics and agent output. Local commands omit provider key variables. Other environment variables, including GitHub credentials used by developer tools, may be inherited. Masking protects recognized values in MECA output. A process running under your account can still use the permissions, credentials and network access available to it.

| Access | What to review |
| --- | --- |
| Local tools, Team and Swarm | [Command permissions, shared files and partial effects](codemode.md#execution-boundaries) |
| Model and MCP traffic | [Provider settings](configuration.md#model-connections) and [MCP credentials, Roots and Sampling](configuration.md#mcp-servers) |
| API and embedded WebUI | [Server token, TLS and allowed origins](server.md#authentication-and-network) |
| App-provided models and tools | [Host registration and private calls](host.md#ownership-and-authentication) |
| Browser and desktop automation | [Environment choices and monitoring](desktop-tools.md#choose-an-environment) |
| Local state and exports | [Key storage and backup](configuration.md#api-key-encryption-and-recovery) and [conversation export](cli.md#conversation-export) |
