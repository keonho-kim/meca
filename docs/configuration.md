# Configuration and recovery

Use `!model` to connect a provider. Use [`!config`](usage.md#session-information) to check the active conversation. The language choices are visible at the top of `!config`. Select automatic detection or a language with Left and Right, then press Enter to save.

The [Monitoring Room](desktop-tools.md#watch-a-running-task) opens automatically when the desktop app has a live agent screen. Change this preference in the desktop app under **Settings → Execution** and **Settings → Extensions**. The setting is `monitoring_room` in the `[ui]` section of `~/.meca/config.toml`. It defaults to `true`. Changing it does not install, enable or disable either extension.

## Interface language

MECA supports English, Korean, Japanese, Simplified Chinese, French, German, Spanish and Brazilian Portuguese. The saved setting applies to your MECA profile. It does not change the language of model replies or translate conversation history.

- In the terminal, open `!config`. Use Left and Right to choose a language. Press Enter to save or Esc to discard the selection.
- In the WebUI or desktop app, use the language menu or **Settings → General**. The desktop app updates its own menu entries, notifications, dialogs and Monitoring Room without restarting. Menus supplied by the operating system follow its language settings.
- **System default** uses the host locale for terminal and CLI messages. On macOS and Windows, MECA checks native preferences if the environment has no locale. The WebUI uses the browser’s preferred languages in order. For a consistent language across devices, choose a specific language.
- Installation, removal, updates, help and the model settings summary use the saved preference when available. Command names, flags, environment variable names, model identifiers, JSON fields and external output retain their original form.

## Model connections

The WebUI model form and [`meca config`](cli.md#global-model) save the global default. A conversation with its own model keeps that selection. API clients can target either `defaultModel` or a `sessionId` in [`setModel`](server.md#common-commands).

Enter a base URL without a generation path. Choose a model by its serving ID. For authenticated providers, supply a key or use an [environment variable](#provider-api-keys). For local models, start the provider first and confirm the loaded context size.

| Provider | ID | Default base URL | Generation API |
| --- | --- | --- | --- |
| Ollama | `ollama` | `http://localhost:11434` | Ollama Chat |
| vLLM | `vllm` | `http://localhost:8000/v1` | Chat Completions |
| SGLang | `sglang` | `http://localhost:8000/v1` | Chat Completions |
| LM Studio | `lm-studio` | `http://localhost:1234` | Responses |
| LiteLLM | `litellm` | `http://localhost:4000/v1` | Chat Completions |
| OpenRouter | `openrouter` | `https://openrouter.ai/api/v1` | Chat Completions |
| OpenAI | `openai` | `https://api.openai.com/v1` | Responses |
| Claude | `claude` | `https://api.anthropic.com/v1` | Messages |
| Gemini | `gemini` | `https://generativelanguage.googleapis.com/v1beta` | GenerateContent |

Search **Model ID** with parts of the ID in any order, such as `deepseek flash 1214`. In the terminal, press Right on **Model ID**, clear an existing value with Ctrl+U, then use Up and Down to highlight a match and Enter to select it. In the WebUI, clear the current selection and type into the field.

For a standalone llama.cpp Chat Completions endpoint, use the `vllm` adapter with its `/v1` base URL. MECA reads the loaded window from `meta.n_ctx` and input support from `architecture.input_modalities` when the server provides them. The training window is not a serving limit. A server that only reports `meta.n_ctx` does not need to implement vLLM's chat tokenizer. When connecting through the LM Studio app's own server, select **LM Studio** instead.

If a saved provider is no longer available, choose another default in `!model` or `meca config`. A conversation with a retired explicit selection keeps its history and will not silently switch providers. Reopen the conversation and save a new model for that session in `!model`, or send [`setModel` with its session ID](server.md#common-commands).

### Provider API keys

Leave **API Key** blank to reuse the encrypted key for this connection or, if none is saved, the first nonempty variable below. A manually entered key takes priority. Automatic detection applies only to the provider’s default endpoint.

| Provider | Environment variables in priority order |
| --- | --- |
| OpenAI | `OPENAI_API_KEY` |
| OpenRouter | `OPENROUTER_API_KEY` |
| Gemini | `GEMINI_API_KEY`, `GOOGLE_API_KEY` |
| Claude | `ANTHROPIC_API_KEY`, `CLAUDE_API_KEY` |

Set variables before starting MECA. In the WebUI they come from the server process. Restart that process to pick up changes. The form shows the variable name and leaves the password field empty. MECA masks the selected secret, keeps it out of saved model settings and excludes these variables from agent shell commands. A shell still has the host account’s [file access](codemode.md#execution-boundaries).

### OpenAI, Gemini and Claude suggestions

The terminal and WebUI show the GPT-6, Gemini 4 and Claude 5.6 chat models in MECA’s built-in list that the selected provider returns for your account. Search uses the same list and order. You can still enter an exact serving ID or reuse a saved connection outside the list. In the terminal, highlight a result with Up or Down. Enter fills the field. A second Enter opens the save prompt. Tab moves to the next field. Press Esc to finish a manual edit before saving it.

Selecting an effort enables thinking. The available levels depend on the model. For example, GPT-6.1 Terra allows Off through Max, Gemini Neon supports Low through XHigh, and Claude Opus 5.6 supports Low through Max. Models with mandatory reasoning do not offer Off. See [OpenAI reasoning](https://developers.openai.com/api/docs/guides/reasoning), [Gemini thinking](https://aistudio.google.com/docs/thinking) and [Claude effort](https://platform.claude.com/docs/en/build-with-claude/effort).

### OpenRouter suggestions

With an empty search, the terminal and WebUI show up to 30 models in [OpenRouter’s weekly token usage order](https://openrouter.ai/docs/api/api-reference/models/list-all-models-and-their-properties). Recommendations require text and image input, text-only output and tool calling.

Type part of a model ID or display name to search the full returned catalog, including models outside those requirements. Search is local and case-insensitive. Clear the query to restore the weekly list. A search result may lack image input or tool calling, which can limit its use in MECA.

Rates are input and output prices in USD per million tokens from the [model catalog](https://openrouter.ai/docs/api/api-reference/models/list-all-models-and-their-properties). `$0` means zero and `—` means unavailable or variable. Routing, caching and other charges can affect the [reported cost](usage.md#reading-the-counters).

### Routing and reasoning

For OpenRouter, choose **Mode** above **Model ID**. In the terminal use Left and Right. **Standard (Balanced)** uses the default route. **Fastest (Nitro)** prioritizes throughput. **Cheapest (Floor)** prioritizes price. MECA saves the model ID with `:nitro` or `:floor` for these priorities. [OpenRouter provider routing](https://openrouter.ai/docs/guides/routing/provider-selection) describes how endpoints are selected.

Routing and reasoning are separate. Leave thinking at its default to use the provider’s automatic setting. **Fold thinking** only changes the display. A model can use reasoning tokens even when no reasoning text appears.

### Local models

Tool use requires native tool calling. Images require image input support. Reasoning controls depend on the selected model and provider.

To use a registered application's model, follow [external host setup](host.md#model-selection-and-request-context).

## MCP servers

Open `!mcp` in the terminal or WebUI. Choose **Add MCP server** or open **MCP servers** to inspect and edit an entry. In the terminal, Right or Enter opens an item and Left or Escape goes back.

1. Choose STDIO for a local command or Streamable HTTP for a remote endpoint. You can also search the registry or import one JSON definition.
2. Choose a name and scope. A project entry is available in that project. A global entry is available across projects. Use distinct names for [direct tool selection](codemode.md#mcp-tools).
3. Check the command or URL before saving. Enabled servers can run code and receive task data automatically. Enable Roots or Sampling only when the server needs the project path or access to model generation.
4. Open the saved server, test the connection and select `tools/list` to inspect its tools. Use the returned cursor to fetch another page. Paging an already displayed response does not repeat the operation.

### Concurrent access

Single sessions, Team peers and Swarm workers in a workspace use the same lazy connection per server revision. Up to four independent requests can overlap per connection. Concurrent discovery of the same tool page shares one in-flight lookup, with each caller ranking its own results. Removing or reconnecting a server cancels pending work on that connection. Inspect possible effects before retrying a change.

Metadata reads can overlap. With request-scoped callbacks, ordinary reads and discovered tools advertising `readOnlyHint` can also overlap. Unknown tools and changes run exclusively. Legacy servers that cannot identify the caller for interactive input or Sampling keep these operations serialized, except for noninteractive runs with Sampling off. Each call has its own progress and inactivity timer. Local process access and arbitrary tool calls retain workspace protection.

Within one Team request, including a Team delegated by Swarm, peers can share the first result of identical HTTP `tools/call` reads. MECA requires a discovered `readOnlyHint` and matching server, arguments, user direction and masking revision. Only enable servers you trust to describe effects accurately. Read-only data can change externally. For a live check, [request a fresh observation](codemode.md#mcp-tools).

Each peer gets its own masked copy. The shared result expires on a new request, a change of direction, reconnection, an observed catalog or resource change, or a possible mutation on that server. Errors, user input, OAuth connections, Sampling, STDIO and unclassified calls are excluded. A small per-Team memory budget bounds retained results. When results cannot be shared, peers perform their own reads.

### Local process

STDIO starts the command in the project directory on the MECA host. Each string is one argument, including empty strings and paths with spaces. The limit is 64 arguments of up to 4,096 UTF-8 bytes each.

In the WebUI, enter one argument per row. Focus the move handle, press Space and use the arrow keys to reorder. Escape exits reorder mode. Use a JSON array for bulk edits or multiline values. To pass a secret, enter its environment variable name in the STDIO form and its value in the secret field.

### HTTP and authentication

Streamable HTTP requires HTTPS except on loopback. You can import a definition like this one.

```json
{"name":"learn","scope":"project","transport":"http","target":"https://learn.microsoft.com/api/mcp"}
```

Enter a bearer token or `{"auth":"oauth"}` in the secret field. For OAuth, follow the displayed link and paste the complete redirect URL into the pending prompt. The default redirect is `http://127.0.0.1:49152/callback`. MECA does not open a callback listener. Paste the response for the current prompt, including its state parameter when supplied. A mismatched response leaves the prompt open. Use HTTPS for issuer and client metadata URLs. A custom callback must use HTTP on `127.0.0.1` with an explicit port from 1 to 65535. Public server cards and registry searches do not forward MCP credentials or follow redirects.

Leaving a saved secret blank preserves it. Clear or replace it before changing the destination.

### Interactive input and apps

Answer pending requests in the terminal or WebUI. Requests appear in arrival order. Invalid form responses stay open for correction. The 90-second inactivity timer pauses while awaiting input. Increasing progress on the active MCP tool call renews the timer. Cancellation remains available. Headless runs decline interactive input. API clients use [`pending` and `respond`](server.md#mcp-operations).

The WebUI can open a self-contained MCP App from a `text/html;profile=mcp-app` resource. Its sandboxed frame can request tool calls and resource reads through the selected server. Open apps only from trusted servers.

## Resource limits

With Swarm selected, use [`!mode`](usage.md#execution-modes) in the terminal or **Settings → Execution** in the WebUI to adjust concurrency without restarting. For manual changes, edit `~/.meca/config.toml` while MECA is stopped. These examples show the defaults.

```toml
context_length = 0
swarm_concurrency = 4

[agent]
max_output_tokens = 0
```

Leave both values at zero for automatic operation. MECA reads serving metadata and uses feedback from real requests. Selecting a model does not send trial prompts to guess its window.

- **Context window** — Direct OpenAI and Claude connections use a 1,000,000-token planning ceiling. A smaller reported limit wins. Gemini uses its reported input limit. OpenRouter uses the smaller available window from the model and its top provider. A positive `context_length` sets a planning limit when capacity is unknown and caps a known window.
- **Local models** — MECA checks the active LM Studio instance or Ollama process before each generation. An unloaded model has no known serving window. With automatic settings MECA leaves it unknown until the server reports a length. A first request can load the model. The next decision then uses its actual window, including after a reload. No generation is needed to measure capacity.
- **Response budget** — OpenAI, OpenRouter and Gemini normally choose the output limit. LM Studio also chooses it while its window is unknown. A smaller user window, a positive `max_output_tokens` or summarization can require an explicit limit. OpenAI models have no assumed 128,000-token output cap. On OpenRouter, omitting an unnecessary output limit leaves more providers eligible.
- **Adaptive sizing** — For APIs that receive an automatic output limit, MECA starts with up to 16,384 tokens. It targets twice the most recent output including reasoning, reduces the previous target by at most a quarter per measured response and normally keeps at least 8,192 tokens in reserve. The model’s output limit and available context take precedence. Missing usage does not reduce the target. Each execution learns independently, including each Team peer, Swarm parent and worker.
- **Recovery** — A confirmed rejection with exact input and positive remaining space can be retried with a smaller automatic output allowance before summarizing history. The recovery attempt sends a fitted limit. Normal automatic routing resumes after success. A confirmed smaller window guides the rest of that execution until the active instance reports a new limit. A token-limited response can continue only when safe. [Partial tool calls](codemode.md#script-environment) never execute.

The output allowance is separate from the input sent for prefill and from billed usage. A provider may process only the uncached portion of the input. Check [usage](usage.md#reading-the-counters) for measured totals across calls.

| Setting | Default | Controls |
| --- | --- | --- |
| `swarm_concurrency` | 4 | Maximum outstanding Swarm assignments across all delegations, from 1 to 16. Single and Team each use one slot. |
| `loop.max_model_seconds` | 600 | Model receive inactivity in seconds |
| `loop.max_context_bytes` | 256 MiB | Byte budget for the working context |

An agent request has no elapsed-time or model-call limit. Calls, including retries and child sessions, can incur provider charges until the task finishes or you stop it. Provider quotas, model inactivity detection and per-operation safeguards still apply. Run `meca upgrade` to migrate an existing configuration.

All agent sessions in a MECA process share four slots for preparing and sending model requests. At most two can use local connections (LM Studio, Ollama or a loopback endpoint). Interactive Swarm workers leave capacity for a parent response. A session waiting for a model does not hold up independent tool work. When the OS reports memory pressure, Swarm lets active sessions finish and admits one at a time until pressure clears.

Use `[compaction]` for summarization and `[diagnostics]` for connection checks. MECA reserves output space before selecting older records. It keeps the active instruction separate and restores it from the journal. The summary request includes its heading for orientation. The summary includes earlier instructions, decisions and execution facts such as changed paths, exit codes, active command IDs and History references. It excludes tool output bodies, command text and diagnostic logs. Recognized standalone image data in older requests is represented by its caption. Originals stay in the journal.

Automatic compaction checks each agent’s input before generation. The Swarm parent, each worker and each Team peer have separate histories. MECA uses tokenization when available, otherwise a request estimate or the latest observation for that session. Cached input occupies context. Cumulative usage across calls or participants does not affect the trigger. With no known window, automatic percentage checks wait for a limit. Manual compaction and recovery from a confirmed capacity error remain available.

| Effective context in tokens | Base trigger in input tokens |
| ---: | ---: |
| Up to 131,072 | 85% rounded up, e.g. 108,800 for 128,000 |
| 262,144 | 209,716 (80%) |
| 524,288 | 393,216 (75%) |
| 1,000,000 and above | 40% rounded up |

Between these points, MECA interpolates the trigger in tokens so a larger window never lowers the base trigger. It can compact sooner to leave room for the next output. Estimated input adds a margin of 2% of the window. This reservation can move the trigger down to half the window at most. A provider’s long-input price tier can start earlier.

The trigger and recent-history target are independent. Automatic compaction targets the largest of 25,600 tokens, one eighth of the agent’s effective window and a positive `compaction.keep_recent_tokens`. Existing positive settings below 25,600 pick up the new floor. An explicit zero still opts out of the recent tail.

| Serving window | Recent token target |
| ---: | ---: |
| 131,072 | 25,600 |
| 262,144 | 32,768 |
| 524,288 | 65,536 |
| 1,000,000 | 125,000 |
| 1,048,576 | 131,072 |

MECA estimates the tail using the latest comparable text density, falling back to three UTF-8 bytes per token. It counts visible results at their projected size and keeps complete call and result groups. Actual retention can vary. A target at or above the base trigger falls back to one quarter of the window. Capacity recovery can shorten the tail further. Manual `!compact` summarizes all eligible history.

With `MECA_LOG_LEVEL=debug`, read the `usage` or `generation_finished` record for a single attempt. `input_tokens` includes cached input when reported. `input_source` distinguishes provider usage, tokenization and estimates. When capacity is known, compare this input with `compact_threshold` for the agent’s `context_window`. For example, 1,000,000 tokens gives a threshold of 400,000 and 1,048,576 gives 419,431. `output_budget` is the local allowance. When `output_limit_omitted` is true, MECA left the limit to the provider. When false, MECA sent the allowance as the limit. `output_tokens` is the reported output when available.

The active request, unfinished call groups and recent context remain available. The next agent request includes the current system instructions and tool definitions. The summary request uses its own instructions without tools. When space is limited, recoverable lookups yield to decisions, changes, checks and unresolved issues. A [saved reference](codemode.md#reusing-tool-results) can also replace an earlier result between ordinary requests, independently of compaction. MECA skips requests with no eligible history, can replace a large transcript with complete receipts locally and rejects automatic summaries that expand the measured text. `!compact` manually requests a summary. A capacity error can trigger earlier recovery. Estimates do not count as billed usage.

Set `MECA_MEMORY_BUDGET_MIB` to adjust the process reservation budget. The default is 512 MiB. The budget limits reservations. [Reported RSS](usage.md#reading-the-counters) measures resident memory and can differ from it. One eighth stays available for completing operations. Each Code Mode script reserves a 64 MiB isolate budget. MECA uses sampled worker startup RSS to leave room for native allocations during concurrent work. A request can wait for in-flight reservations to return. If retained context alone prevents admission, reduce the working set or raise the budget. For example, run `MECA_MEMORY_BUDGET_MIB=1024 meca` to allow more simultaneous work. Admission for additional Swarm workers accounts for the observed native footprint of active workers, the candidate and a control worker. It leaves room for the owner to stop an active process. All workers still require actual memory headroom.

## Local state

| Path relative to `~/.meca` | Contents |
| --- | --- |
| `config.toml` | Language, default model, role inference, loop/compaction budgets and TUI preferences |
| `prompts/single/`, `prompts/team/`, `prompts/swarm/` | Each profile owns `system.md` and `compaction.md`. Swarm uses its own parent profile and loads Single or Team for each child. Installation refreshes unchanged defaults. |
| `runtime/` | Private executables for TypeScript, workerd, ripgrep, ast-grep and RTK OSS |
| `sessions/` | Project conversations, private workers and disposable project metadata snapshots |
| `credentials.db` | Encrypted provider credentials and MCP secrets |
| `credential-keys/keys.db` | Versioned encryption keys |
| `server.token` | Default server token, configurable with `--token-file` |
| `server-requests/<project-scope>/requests.db` | Admission digests, sessions and terminal states |
| `logs/` | Diagnostic logs, with level set by `MECA_LOG_LEVEL` |
| `skills/<name>/SKILL.md` | Personal skills |
| `mcp/servers.json` | MCP registrations, with secrets stored separately |

MECA preserves edited prompt files on upgrade. A warning about a tool or action in the active system prompt means that a written invocation does not match the current capability snapshot. Review it against the [tool contract](codemode.md).

### API key encryption and recovery

Stop MECA and back up the entire `~/.meca` directory. Back up project files separately. Keep `credentials.db` and `credential-keys/keys.db` together. Under the default local configuration, anyone with both databases can decrypt saved credentials. Protect backups accordingly.

Set `MECA_CREDENTIAL_KEYRING=1` when saving a credential to enable OS-backed protection for newly created keys. The store wraps each new AES-256 key using HPKE with ML-KEM-768 and X25519. The private key lives in the OS keyring under `meca.hpke.v1`. Linux requires a working Secret Service session.

Once initialized, the store continues using the keyring for new versions even if the variable is removed. Keys stored locally remain readable without the keyring. Preserve the OS keyring when moving or backing up an installation. Database backups alone cannot recover wrapped keys. Losing keyring access causes a failure and never silently creates a replacement key.

Restore files under the account that runs MECA. On Unix, use `0700` for private directories and `0600` for databases. On Windows, restrict the access control list to the account running MECA, SYSTEM and local administrators. If a required encryption key is lost and no backup exists, re-enter the affected credentials.

See [upgrade and cancellation](cli.md#upgrade) before replacing the executable or migrating saved conversations.

## Troubleshooting

- **Bundled runtime unavailable** — Check the [platform requirements](releases.md#release-archives) and write and execute access under `~/.meca/runtime/`. For a failed integrity check, stop MECA and move the affected runtime directory aside. A verified MECA binary restores missing tools on demand.
- **Model unavailable** — Run `meca --diagnose`. Check the endpoint, model ID and credentials.
- **MCP connection failed** — Check the executable or URL and authentication. Reconnect after a transport failure. Inspect any partial effects before retrying.
- **Storage error** — Check ownership, permissions and disk space. Preserve the original files before attempting recovery.
- **Logs** — Server and CLI diagnostics go to stderr. Terminal logs live under `~/.meca/logs/run-<id>/current.jsonl`. Set `MECA_LOG_LEVEL=debug` for more detail. Remove private data before sharing reports.
