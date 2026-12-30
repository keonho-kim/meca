// Purpose: Describe public outcomes in a single localized disclosure heading.
// Pattern: Bounded display of attention items, coordination and ordinary effects.
// Usage: ToolCalls keeps individual requests and outputs available on expansion.
// Related: webui/src/pages/workspace/model/timeline/command-runs.ts, internal/tui/viewport/command_intent.go.
import type { commandCounts } from '@/pages/workspace/model/timeline/command-runs';
import type { useLocale } from '@/shared/i18n';

export function commandLabel(c: ReturnType<typeof commandCounts>, t: ReturnType<typeof useLocale>) {
  const effects = [...c.effects.values()].sort(
    (a, b) => a.rank - b.rank || compare(a.key, b.key) || compare(a.target, b.target)
  );
  const intents = [...c.actions.keys()].filter((name) => name !== 'actionCommands');
  const parts: string[] = [];
  const executed =
    c.complete + effects.reduce((n, e) => n + (e.key === 'effect_nonzero' ? e.count : 0), 0);
  if (intents.length) parts.push(intents.map((k) => t(k)).join(' · '));
  const singleControl =
    intents.length > 0 && c.running + c.complete + c.error + c.interrupted + c.skipped === 1;
  const status = (label: string, n: number) => n && (singleControl ? label : `${label} ${n}`);
  if (c.running || c.error || c.skipped || c.interrupted) {
    parts.push(
      [
        status(t('running'), c.running),
        c.complete && c.running
          ? `${t('swarmCompleted')} ${c.complete}/${c.complete + c.running + c.error + c.interrupted + c.skipped}`
          : status(t('swarmCompleted'), c.complete),
        status(t('failed'), c.error),
        status(t('interrupted'), c.interrupted),
        status(t('toolSkipped'), c.skipped),
      ]
        .filter(Boolean)
        .join('  |  ')
    );
  } else if (c.complete || executed > 1)
    parts.push(executed === 1 ? t('commandExecuted') : t('commandsExecuted', { count: executed }));
  for (const { key, count, target } of effects.slice(0, 3)) parts.push(t(key, { count, target }));
  if (effects.length > 3) parts.push(t('effect_otherEffects', { count: effects.length - 3 }));
  return {
    text: parts.join(' · ') || t('running'),
    coordination: intents.length > 0 || effects.some((e) => e.rank === 1),
    attention: !!c.error || effects[0]?.rank === 0,
  };
}
function compare(a: string, b: string) {
  return a < b ? -1 : a > b ? 1 : 0;
}
