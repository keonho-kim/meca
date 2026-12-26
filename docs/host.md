# External execution hosts

## Server clients, providers and execution hosts

Use [the server API](server.md) to submit work, read state and follow progress. Built-in providers and [MCP servers](configuration.md#mcp-servers) work directly with MECA. Enable `--external-host` when a trusted application also needs to answer calls from MECA. For example, an editor can supply its own model connection or a tool that modifies the active document.

MECA manages context, scheduling and history. The application manages its provider credentials, document access and execution resources. For a normal provider connection, use [model settings](configuration.md#model-connections).

## Connection and request sequence

Start MECA in one terminal. In a second terminal at the repository root, run the reference host under the same account. This example uses the default listener and token path.

```sh
# Terminal 1
meca /path/to/project --server --external-host

# Terminal 2
MECA_TOKEN="$(cat ~/.meca/server.token)" bun run --cwd examples/host mock
```

The [mock](../examples/host/mock.ts) provides a fixed model response. Select app `example`, reference `chat`, version `v1` and model ID `example-model`. Use the [TypeScript client](../examples/host/client.ts) as a reference for registration and replies.

After registration, [select the model](#model-selection-and-request-context), [create a conversation and start a task](server.md#common-commands). Watch public task events for progress. Keep the private host subscription open to answer calls.

## Ownership and authentication

Start the [server](server.md#startup) with the host flag. Supply its current Bearer token to the trusted application. WebUI cookies cannot register a host. The app receives only calls routed to it. An unavailable external tool fails without falling back to a local command. Choose distinct names for app functions. MECA reserves `codemode`, `history`, `team`, `swarm`, internal operation names and the built-in groups enabled for this task. App functions retain their own argument schemas.

## Registration and protocol

Register an immutable model or tool catalog, then subscribe to private events before submitting work. See the [wire contract](../api/meca/v1/host.proto) for the envelope fields. Use a new catalog version for changed definitions. Keep the returned connection ID for this connection only.

Use `HostRegistration.manifest` for the protocol, app, version, key, optional replacement and model descriptors. Supply app-defined tools as a JSON array in `toolsJson` (Base64 in Protobuf JSON). A registration may instead supply `registrationJson` for the entire manifest. Combining the two forms is invalid. The private POST endpoints accept Protobuf binary and JSON. Request a binary success reply with `Accept: application/protobuf`. Host events on SSE use JSON.

| Identifier | Meaning |
| --- | --- |
| Registration `protocol: "meca.host.v2"` | Current private execution message contract |
| Registration `version`, such as `"v1"` | App-owned immutable model/tool catalog version, reused in selections |
| Public API `/v1` and Protobuf `meca.v1` | Server transport namespace, independent of the host protocol and app catalog |

| HTTP | RPC | Purpose |
| --- | --- | --- |
| `POST /v1/host` | `HostService.RegisterHost` | Register a protocol, app identity, catalog version, model descriptors and tool definitions |
| `GET /v1/host/events?connection_id=…&after=…` | `HostService.WatchHost` | Receive private execution calls and cancellation/release notices |
| `POST /v1/host/calls/{callId}/events` | `HostService.RespondHost` | Return ordered normalized responses |

## Model selection and request context

Send `setModel` to `POST /v1/command` with a registered external reference. Use `sessionId` instead of `defaultModel` for one conversation.

```json
{
  "setModel": {
    "defaultModel": true,
    "model": "example-model",
    "external": {"app": "example", "ref": "chat", "version": "v1"}
  }
}
```

The following example requires a separate app catalog that provides a canvas tool. Select the catalog per task using `hostContext.toolVersion`. Omit `hostContext` to use ordinary local tools.

```json
{
  "start": {
    "sessionId": "session_…",
    "key": "unique-request-key",
    "text": "Update the selected canvas",
    "hostContext": {
      "app": "example",
      "revision": "selection-r4",
      "instructions": "Use the selected canvas for this request.",
      "toolVersion": "v1",
      "externalOnly": true
    }
  }
}
```

## Private calls and payloads

A call includes `deadline` only when the caller supplies one. Without a deadline, keep the call active until completion or cancellation. Honor `cancel` even when a deadline is present.

Payloads are UTF-8 JSON. The [registry](../internal/host/contracts.go), [model adapter](../internal/provider/external/) and [tool adapter](../internal/tools/external/) define their contents. Preserve the exact field names in each contract.

| Kind | Input | Terminal result |
| --- | --- | --- |
| `model.prepare` | `ModelRef`, lossless `Request` | `Ref`, `Budget` (`Window`, `InputTokens`, `OutputTokens`), `InputSource` |
| `model.generate` | `Ref` | Serial model events ending with `Done=true` |
| `model.tokens` | `ModelRef`, `Model`, `Before`, `After` | `Before`, `After` token counts without generation, only when the host advertises `tokenComparison` |
| `tool.prepare` | Frozen `Call`, `Scope`, request `Context`, `Binding` | `Ref`, echoed `Binding`, `Revision`, `Preparation` |
| `tool.execute` | Frozen `Prepared`, same `Call` | Echoed `Ref`, `Binding`, normalized `Result` |
| `cancel` | Call ID in the envelope | Cancel owned work and collect actual partial effects |
| `release` | Preparation reference in the envelope's call-ID field | Release unused preparation resources |

A host can advertise `tokenComparison` when it can count both representations for the selected model. MECA can then compare [lossless JSON representations](codemode.md#automatic-previews) without generating a response. Leave the capability unset if the host cannot count tokens.

## Effects and cleanup

Bind each preparation to its original arguments, connection and target revision. Check the target before executing and report partial effects on failure. Cancel owned work when requested and release preparation resources.

## Ordering, reconnect and limits

The registry allows 16 concurrent calls, 64 MiB per payload and 8 MiB per event. Respond with contiguous sequence numbers starting at 1. Retry a lost acknowledgement with identical response bytes. Reconnect using the last complete event cursor. For a multipart message, advance only after receiving the final part.

Never repeat an effect just because delivery failed. After process restart, inspect the actual target before resuming. The app's response acknowledgement and MECA's durable task completion are separate signals.

[Task admission and recovery](server.md#request-state-and-restoration) · [Code Mode tool selection](codemode.md#app-provided-tools)
