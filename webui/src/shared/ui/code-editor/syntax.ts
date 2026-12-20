// Purpose: Tokenize editor text within the highlighting budget.
// Pattern: Cancellable streaming tokenizer.
// Usage: The editor owns cancellation and removes painted ranges on edits, preview and unmount.
// Related: webui/src/shared/ui/code-editor/index.tsx, webui/src/shared/lib/code-language/index.ts.
import { type applyHighlightRangesFlat, tokenizeStreaming } from '@astryxdesign/core/CodeBlock';

export function canHighlight(text: string) {
  if (text.length > 65536) return false;
  let lines = 1,
    length = 0;
  for (let i = 0; i < text.length; i++) {
    if (text.charCodeAt(i) === 10) {
      if (++lines > 2000) return false;
      length = 0;
    } else if (++length > 8192) return false;
  }
  return true;
}

export async function syntaxTokens(text: string, language: string, signal: AbortSignal) {
  if (!canHighlight(text)) return;
  signal.throwIfAborted();
  const lines: Parameters<typeof applyHighlightRangesFlat>[1] = [];
  const budget = new AbortController();
  let count = 0;
  await tokenizeStreaming(
    text,
    language,
    (batch) => {
      signal.throwIfAborted();
      for (const line of batch) {
        count += line.length;
        if (count > 4096) {
          budget.abort();
          return;
        }
        lines.push(line);
      }
    },
    AbortSignal.any([signal, budget.signal])
  );
  signal.throwIfAborted();
  if (!budget.signal.aborted) return lines;
}
