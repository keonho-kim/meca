// Purpose: Show code executions and their host tools with nested requests and inline results.
// Pattern: Astryx Collapsible trigger containing read-only ChatToolCalls metadata.
// Usage: Saved and live rows share stable execution identities and lazy result reads.
// Related: webui/src/pages/workspace/ui/chat/detail-content.tsx, webui/src/pages/workspace/ui/chat/tool-request.tsx.
import { ChatMessage, ChatMessageBubble, ChatToolCalls } from '@astryxdesign/core/Chat';
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Network, SquareTerminal } from 'lucide-react';
import { memo, useMemo } from 'react';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import {
  mergeToolEvents,
  toolGroupIdentity,
  toolIdentity,
} from '@/pages/workspace/model/timeline/chat-events';
import { codeCall, commandCounts } from '@/pages/workspace/model/timeline/command-runs';
import { toolStatus } from '@/pages/workspace/model/timeline/tool-status';
import { commandLabel } from '@/pages/workspace/ui/chat/command-label';
import { DetailContent } from '@/pages/workspace/ui/chat/detail-content';
import { ToolRequest } from '@/pages/workspace/ui/chat/tool-request';
import { useDisclosure } from '@/pages/workspace/ui/chat/use-tool-disclosure';
import type { EventJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type ToolProps = { target: Target; sequence?: string };
export const ToolCalls = memo(function ToolCalls({
  events,
  sequence,
  saved = false,
  target,
}: ToolProps & { events: EventJson[]; saved?: boolean }) {
  const { open, setOpen, id } = useDisclosure(target, toolGroupIdentity(events[0]), sequence);
  const t = useLocale();
  const source = useWorkspaceStore((state) => (saved ? state.events : null));
  const entries = useMemo(() => {
    if (!source?.length) return events;
    const keys = new Set(events.map((event) => toolGroupIdentity(event) ?? toolIdentity(event)));
    keys.delete(undefined);
    const live = source.filter(
      (event) =>
        event.workspaceId === target.workspace &&
        event.sessionId === target.session &&
        event.kind !== 'tool_proposed' &&
        keys.has(toolGroupIdentity(event) ?? toolIdentity(event))
    );
    return live.length ? mergeToolEvents(events, live) : events;
  }, [events, source, target.workspace, target.session]);
  const compact = codeCall(entries[0]);
  const contents = (!compact || open) && (
    <VStack gap={2} width="100%">
      {entries.map((event, index) => (
        <ToolEntry
          key={toolIdentity(event) ?? index}
          event={event}
          target={target}
          sequence={sequence}
        />
      ))}
    </VStack>
  );
  const counts = useMemo(() => (compact ? commandCounts(entries) : null), [entries, compact]);
  const label = counts && commandLabel(counts, t);
  return (
    <ChatMessage sender="assistant" name={events[0]?.agent || 'MECA'} data-testid="tool-message">
      <ChatMessageBubble variant="ghost" width="100%">
        {counts ? (
          <Collapsible
            data-testid="command-run"
            data-command-key={id}
            aria-keyshortcuts="Control+o"
            isOpen={open}
            onOpenChange={setOpen}
            chevronPosition="end"
            trigger={
              <HStack align="center" gap={2}>
                <Icon
                  icon={label?.coordination ? Network : SquareTerminal}
                  size="sm"
                  color={label?.attention ? 'warning' : 'secondary'}
                />
                <Text type="supporting" hasTabularNumbers color="secondary">
                  {label?.text}
                </Text>
              </HStack>
            }
          >
            {contents}
          </Collapsible>
        ) : (
          contents
        )}
      </ChatMessageBubble>
    </ChatMessage>
  );
});
const ToolEntry = memo(function ToolEntry({
  event,
  target,
  sequence,
}: ToolProps & { event: EventJson }) {
  const t = useLocale(),
    { open, setOpen, id } = useDisclosure(target, toolIdentity(event), sequence, !codeCall(event));
  const status = toolStatus(event),
    reference = event.tool?.reference,
    name =
      event.tool?.name === 'codemode'
        ? t('commandScript')
        : event.tool?.name === 'append_file'
          ? t('toolAppend')
          : event.tool?.name === 'patch_file'
            ? t('toolPatch')
            : (event.tool?.name ?? t('toolResult'));
  return (
    <VStack
      data-testid="tool-entry"
      width="100%"
      gap={0}
      paddingInlineStart={event.tool?.parentExecutionId ? 4 : 0}
    >
      <Collapsible
        data-testid="tool-disclosure"
        data-command-key={codeCall(event) ? undefined : id}
        data-slot="tool-disclosure"
        data-tone="tool"
        isOpen={open}
        onOpenChange={setOpen}
        chevronPosition="start"
        trigger={
          status === 'skipped' ? (
            <Text type="supporting" color="secondary">
              {name} · {t('toolSkipped')}
            </Text>
          ) : (
            <ChatToolCalls
              data-testid="tool-calls"
              calls={[{ key: toolIdentity(event), name, status }]}
            />
          )
        }
      >
        {open && (
          <VStack gap={4} width="100%" data-testid="tool-content">
            {event.tool && <ToolRequest target={target} tool={event.tool} />}
            {reference ? (
              <DetailContent
                key={JSON.stringify(reference)}
                target={target}
                source={{ tool: reference, view: 'TOOL_RESULT' }}
              />
            ) : (
              <Text type="supporting" color="secondary">
                {event.tool?.summary || t(status === 'skipped' ? 'toolSkipped' : 'running')}
              </Text>
            )}
          </VStack>
        )}
      </Collapsible>
    </VStack>
  );
});
