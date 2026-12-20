# WebUI license inputs

[The notice generator](../webui/scripts/notices.ts) reads licenses from locked packages. These local copies supply the license when a specific package omits its root text.

| Package | Local text | Upstream source |
| --- | --- | --- |
| Astryx Core and Neutral 0.7.26 | [MIT](../webui/licenses/astryx-0.7.26.LICENSE) | [Astryx license](https://github.com/meta/astryx/blob/v0.7.26/LICENSE) |
| @bufbuild/protobuf 2.17.0 | [Apache and BSD](../webui/licenses/protobuf-2.17.0.LICENSE) | [Project license](https://github.com/bufbuild/protobuf-es/blob/v2.17.0/LICENSE) and [varint notice](https://github.com/bufbuild/protobuf-es/blob/v2.17.0/packages/protobuf/src/wire/varint.ts) |
| StyleX 0.19.2 | [License](../webui/licenses/stylex-0.19.2.LICENSE) | [StyleX license](https://github.com/facebook/stylex/blob/0.19.2/LICENSE) |

Regenerate the notices with `sh scripts/build-ui.sh` from the repository root. An unrecognized omission stops the build. Verify the exact upstream version and license before adding a fallback. The generated notices include Material glyphs compiled into local SVGs.

The release archive contains `WEBUI_THIRD_PARTY_NOTICES.txt`. The embedded server publishes the same notices at `/ui/THIRD_PARTY_NOTICES.txt`.
