# MECA — The Coding Agent

## Configure the default model from the CLI

Use [`meca config`](https://github.com/keonho-kim/meca/blob/main/docs/cli.md#global-model) to check or change your global model without opening the terminal interface or creating a conversation. Existing conversations with their own model keep that selection.

```sh
meca config
meca config --provider openrouter --model deepseek/deepseek-v4.1-flash-1214:floor
meca config --thinking-level max
meca config --thinking auto
```

- **Check your settings.** Running `meca config` without options reads local settings and shows the key source without revealing the key.
- **Change only what you need.** Supply both `--provider` and `--model` for initial setup or when switching providers. Use `--endpoint` for a custom server. A specific thinking level enables reasoning. Use `--thinking off` to disable it on supported models or `--thinking auto` to restore provider defaults.
- **Choose how to supply a key.** Omit `--api-key` to reuse a saved key or automatically read a [provider environment variable](https://github.com/keonho-kim/meca/blob/main/docs/configuration.md#provider-api-keys) at the default endpoint. Use `--api-key KEY` to save an encrypted key for the selected connection. Command-line arguments can appear in process listings.

MECA checks changes against provider metadata without generating a response. If the provider is unreachable, the model is missing or a requested setting is unsupported, the previous default stays in place.

## Installation and upgrade

Run `meca upgrade` to update. For a new installation, [verify and extract the archive](https://github.com/keonho-kim/meca/blob/main/docs/releases.md#release-archives) for macOS ARM64, Linux ARM64 or Linux AMD64 and run `./meca install`. If an older updater still passes `--no-shell`, back up `~/.meca` and run `./meca install --migrate-sessions` from the extracted archive.
