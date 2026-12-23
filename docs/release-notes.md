# MECA — The Coding Agent

## Track usage across conversations

Open [`!usage`](https://github.com/keonho-kim/meca/blob/main/docs/usage.md#usage-dashboard) in the terminal to see total cost, input and output tokens, cache hits and spending by provider and model. The charts show the last 14 days of completed requests in UTC.

- Press Tab or Left/Right to switch between all saved conversations and the current one. Press Enter to refresh and Esc to return to chat.
- In the WebUI, `!usage` opens execution settings with both sets of totals. Team and Swarm work counts once through the parent conversation. Deleted conversations are excluded.
- MECA uses reported charges when available. `≈` marks totals that include estimates from standard token prices. A trailing `+` means some charges are unknown. Earlier records without a model attribution remain in the total.

## Choose a model and reasoning level

The terminal and WebUI pickers show a curated selection of GPT-6, Gemini 4 and Claude 5.6 chat models available to your account. Search uses the same list. Existing connections and manually entered IDs remain available.

In `!model`, Enter now reviews the highlighted model’s full ID. Tab fills the field so you can keep editing. Selecting an effort enables reasoning. The available levels and the option to turn thinking off depend on the model.

## Configure the default from the CLI

[`meca config`](https://github.com/keonho-kim/meca/blob/main/docs/cli.md#global-model) displays local settings without opening a conversation. Supply a provider and model for initial setup or when switching providers. You can then change individual settings.

```sh
meca config --provider openai --model gpt-6.1-terra
meca config --thinking-level high
meca config
```

Use a saved key or a [provider environment variable](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#provider-api-keys) at the default endpoint. An explicit `--api-key KEY` saves an encrypted key for that connection. Command-line arguments may appear in process listings.

## Installation and upgrade

Stop running MECA sessions and [back up your state](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#api-key-encryption-and-recovery). Run `meca upgrade` to install the updated binary and migrate saved sessions for per-model cost tracking. Run it even if you installed an earlier build with the same date tag.

For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) for macOS ARM64, Linux ARM64 or Linux AMD64 and run `./meca install`. For a manual upgrade, run `./meca install --migrate-sessions` from the extracted directory.
