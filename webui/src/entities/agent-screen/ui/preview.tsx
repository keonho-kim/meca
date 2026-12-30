// Purpose: Draw a read-only preview and pointer using only the most recent frame.
// Pattern: Visible-surface query with cancellation, digest reuse and immediate release.
// Usage: The desktop room and the local browser dialog own the mounted previews.
// Related: webui/src/entities/agent-screen/api/views.ts, webui/src/app/styles/content.css.
import { Icon } from '@astryxdesign/core/Icon';
import { HStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { MousePointer2 } from 'lucide-react';
import { memo, useCallback, useEffect, useRef, useState } from 'react';
import {
  type AgentView,
  capture,
  type Frame,
  type Target,
} from '@/entities/agent-screen/api/views';
import { useLocale } from '@/shared/i18n';

// Polling counters and digests are transport state. Publish only pixels
// and pointer changes to the rendered tile.
function display(frame: Frame | null) {
  return frame && { png: frame.png, point: frame.point };
}

export const Preview = memo(function Preview({
  target,
  view,
}: {
  target: Target;
  view: AgentView;
}) {
  const t = useLocale();
  const cache = useQueryClient();
  const queryKey =
    target === 'room'
      ? ['room-frame', view.id]
      : ['view', target.workspace, target.session, view.id];
  const { data, isError, refetch } = useQuery({
    queryKey,
    queryFn: ({ signal }) =>
      capture(target, view.id, cache.getQueryData<Frame | null>(queryKey), signal),
    select: display,
    retry: false,
    gcTime: 0,
    refetchInterval: (q) =>
      q.state.status === 'error'
        ? 3000
        : 650 *
          (target === 'room'
            ? 2 ** (q.state.data?.unchanged ?? 0)
            : 1 + (q.state.data?.unchanged ?? 0)),
    refetchIntervalInBackground: false,
  });
  const prior = useRef(view.revision);
  useEffect(() => {
    if (view.revision === prior.current) return;
    prior.current = view.revision;
    // An action dirties just this tile. Don't interrupt an already fresh capture.
    void refetch({ cancelRefetch: false });
  }, [view.revision, refetch]);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const png = data?.png;
  const attach = useCallback(
    (node: HTMLImageElement | null) => {
      if (!node || !png) return;
      const url = URL.createObjectURL(png);
      node.src = url;
      return () => URL.revokeObjectURL(url);
    },
    [png]
  );
  if (isError || !png)
    return <Text role="status">{t(isError ? 'unavailableView' : 'loading')}</Text>;
  const x = (data.point?.[0] ?? -1) / size.width;
  const y = (data.point?.[1] ?? -1) / size.height;
  return (
    <figure data-slot="agent-screen">
      <img
        alt={view.name}
        ref={attach}
        decoding="async"
        draggable={false}
        onLoad={(e) => {
          const { naturalWidth: width, naturalHeight: height } = e.currentTarget;
          setSize((old) =>
            old.width === width && old.height === height ? old : { width, height }
          );
        }}
      />
      {x >= 0 && y >= 0 && x <= 1 && y <= 1 && (
        <HStack
          aria-hidden="true"
          data-slot="agent-offset"
          width={`${x * 100}%`}
          height={`${y * 100}%`}
          gap={0}
        >
          <HStack data-slot="agent-pointer" data-left={x > 0.65} data-top={y > 0.78} gap={0}>
            <Icon icon={MousePointer2} />
            <Text type="label">{view.name}</Text>
          </HStack>
        </HStack>
      )}
    </figure>
  );
});
