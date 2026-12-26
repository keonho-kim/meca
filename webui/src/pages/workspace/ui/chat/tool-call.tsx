// Purpose: Show code executions and their host tools with nested requests and inline results.
// Pattern: Astryx Collapsible trigger containing read-only ChatToolCalls metadata.
// Usage: Saved and live rows share stable execution identities and lazy result reads.
// Related: webui/src/pages/workspace/ui/chat/detail-content.tsx, webui/src/pages/workspace/ui/chat/tool-request.tsx.
import { ChatMessage, ChatMessageBubble, ChatToolCalls } from '@astryxdesign/core/Chat';
import { Collapsible } from '@astryxdesign/core/Collapsible';
import { VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { memo, useMemo, useState } from 'react';
import {
  mergeToolEvents,
  toolGroupIdentity,
  toolIdentity,
} from '@/pages/workspace/model/chat-events';
import { type Target, useWorkspaceStore } from '@/pages/workspace/model/store';
import { toolStatus } from '@/pages/workspace/model/tool-status';
import { DetailContent } from '@/pages/workspace/ui/chat/detail-content';
import { ToolRequest } from '@/pages/workspace/ui/chat/tool-request';
import type { EventJson } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

type ToolProps = { target: Target };
export const ToolCalls = memo(function ToolCalls({
  events,
  saved = false,
  target,
}: ToolProps & { events: EventJson[]; saved?: boolean }) {
  const batch = toolGroupIdentity(events[0]),
    identity = toolIdentity(events[0]);
  // Draft-only updates keep the event-array identity, so no per-token filtering runs.
  const source = useWorkspaceStore((state) => (saved ? state.events : null));
  const live = useMemo(
    () =>
      source?.filter(
        (event) =>
          event.workspaceId === target.workspace &&
          event.sessionId === target.session &&
          !!toolIdentity(event) &&
          event.kind !== 'tool_proposed' &&
          (batch ? toolGroupIdentity(event) === batch : toolIdentity(event) === identity)
      ) ?? [],
    [source, target.workspace, target.session, batch, identity]
  );
  const entries = useMemo(
    () => (live.length ? mergeToolEvents(events, live) : events),
    [events, live]
  );
  return (
    <ChatMessage sender="assistant" name={events[0]?.agent || 'MECA'} data-testid="tool-message">
      <ChatMessageBubble variant="ghost" width="100%">
        <VStack gap={4} width="100%">
          {entries.map((event, index) => (
            <ToolEntry key={toolIdentity(event) ?? index} event={event} target={target} />
          ))}
        </VStack>
      </ChatMessageBubble>
    </ChatMessage>
  );
});
const ToolEntry = memo(function ToolEntry({ event, target }: ToolProps & { event: EventJson }) {
  const t = useLocale(),
    [open, setOpen] = useState(false);
  const status = toolStatus(event),
    reference = event.tool?.reference,
    name =
      event.tool?.name === 'append_file'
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
