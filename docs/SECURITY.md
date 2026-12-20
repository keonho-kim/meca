# Security reporting

Report vulnerabilities privately. Keep reproduction details, credentials and private data out of public issues.

## Private reports

Use **Report a vulnerability** in the repository's [Security Advisories](https://github.com/keonho-kim/meca/security/advisories) when available. Otherwise, request a private contact through [Issues](https://github.com/keonho-kim/meca/issues) without disclosing the vulnerability.

Include the release tag or source commit, operating system, affected interface and minimal steps to reproduce the issue. Replace real keys, tokens, conversations and project data with sanitized examples. Use the [contribution policy](./CONTRIBUTING.md) for ordinary bugs.

## Security boundaries

MECA runs tools without a per-operation approval prompt. The project directory does not sandbox local commands. Give access only to trusted users and applications. A disconnect leaves accepted server tasks running. [Cancel the task](server.md#request-state-and-restoration) and inspect any partial changes before retrying.

| Access | What to review |
| --- | --- |
| Local tools, Team and Swarm | [Command permissions, shared files and partial effects](codemode.md#execution-boundaries) |
| Model and MCP traffic | [Provider settings](configuration.md#model-connections) and [MCP credentials, Roots and Sampling](configuration.md#mcp-servers) |
| API and embedded WebUI | [Server token, TLS and allowed origins](server.md#authentication-and-network) |
| App-provided models and tools | [Host registration and private calls](host.md#ownership-and-authentication) |
| Local state and exports | [Key storage and backup](configuration.md#api-key-encryption-and-recovery) and [conversation export](cli.md#conversation-export) |
