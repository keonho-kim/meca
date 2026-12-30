// Purpose: Show active browser and native surfaces together in one read-only Wails window.
// Pattern: Adaptive gallery with ID-based focus and no off-page frame subscriptions.
// Usage: A double click, the tile button or Escape switches between gallery and detail.
// Related: webui/src/entities/agent-screen/ui/preview.tsx, internal/desktop/shell/monitor.go.
import { Center } from '@astryxdesign/core/Center';
import { Grid } from '@astryxdesign/core/Grid';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AppWindow,
  ChevronLeft,
  ChevronRight,
  Expand,
  Globe,
  LayoutGrid,
  MonitorPlay,
} from 'lucide-react';
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Preview, type Screens, screens } from '@/entities/agent-screen';
import { setServerLanguage, useServerSession } from '@/entities/server-session';
import { gallery } from '@/pages/monitor/model/gallery';
import { useLocale } from '@/shared/i18n';

export default function MonitoringRoom() {
  const t = useLocale();
  const connected = useServerSession((s) => s.connected && s.desktopTheme !== null);
  const [visible, setVisible] = useState(!document.hidden);
  const [focused, setFocused] = useState('');
  const [offset, setOffset] = useState(0);
  const stage = useRef<HTMLDivElement>(null);
  const [bounds, setBounds] = useState({ width: 0, height: 0 });
  useLayoutEffect(() => {
    const element = stage.current;
    if (!element) return;
    const resize = new ResizeObserver(([entry]) => {
      if (!entry) return;
      const { width, height } = entry.contentRect;
      setBounds((old) => (old.width === width && old.height === height ? old : { width, height }));
    });
    resize.observe(element);
    return () => resize.disconnect();
  }, []);
  useEffect(() => {
    const changed = () => setVisible(!document.hidden);
    document.addEventListener('visibilitychange', changed);
    return () => document.removeEventListener('visibilitychange', changed);
  }, []);
  const active = visible && connected;
  const cache = useQueryClient();
  useEffect(() => {
    if (!active) void cache.cancelQueries({ queryKey: ['room-screens'] });
  }, [active, cache]);
  const query = useQuery({
    queryKey: ['room-screens'],
    queryFn: ({ signal, queryKey }) =>
      screens('room', signal, cache.getQueryData<Screens>(queryKey)),
    enabled: active,
    // One outstanding change request for the entire gallery. Batch bursts
    // between requests and back off on transport errors.
    refetchInterval: (q) => {
      if (q.state.fetchStatus === 'fetching') return false;
      if (q.state.status === 'error') return 3000;
      return q.state.data?.revision ? 150 : 1000;
    },
    refetchIntervalInBackground: false,
    refetchOnWindowFocus: true,
    gcTime: 0,
    retry: false,
  });
  const language = query.data?.language;
  useEffect(() => {
    if (language && language !== useServerSession.getState().language) setServerLanguage(language);
  }, [language]);
  const all = query.data?.views ?? [];
  const current = all.find((v) => v.id === focused);
  const { columns, capacity, rows } = gallery(
    bounds.width,
    bounds.height,
    current ? 1 : all.length
  );
  const pages = Math.max(1, Math.ceil(all.length / capacity));
  const page = Math.min(pages - 1, Math.floor(offset / capacity));
  const first = page * capacity;
  const tiles = current ? [current] : all.slice(first, first + capacity);
  const back = useCallback(() => {
    const index = all.findIndex((v) => v.id === focused);
    if (index >= 0) setOffset(index);
    setFocused('');
  }, [all, focused]);
  useEffect(() => {
    if (!focused) return;
    if (!current) {
      setFocused('');
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') back();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [current, focused, back]);
  return (
    <VStack data-slot="monitor-room" gap={0}>
      <HStack
        data-slot="room-bar"
        align="center"
        justify="between"
        gap={2}
        paddingInline={4}
        paddingBlock={3}
      >
        <HStack align="center" gap={2}>
          <Icon icon={MonitorPlay} />
          <Text weight="semibold">{t('monitorRoom')}</Text>
          <Text data-slot="room-total" role="status">
            {all.length}
          </Text>
        </HStack>
        {current ? (
          <Text type="supporting" color="secondary">
            {t('roomGrid')} · Esc
          </Text>
        ) : pages > 1 ? (
          <HStack align="center" gap={1}>
            <IconButton
              variant="ghost"
              label={t('pagePrevious')}
              icon={<Icon icon={ChevronLeft} />}
              isDisabled={page === 0}
              onClick={() => setOffset(first - capacity)}
            />
            <Text type="supporting">
              {page + 1} / {pages}
            </Text>
            <IconButton
              variant="ghost"
              label={t('pageNext')}
              icon={<Icon icon={ChevronRight} />}
              isDisabled={page + 1 >= pages}
              onClick={() => setOffset(first + capacity)}
            />
          </HStack>
        ) : (
          <Text data-slot="room-hint" color="secondary" type="supporting">
            {t('roomHint')}
          </Text>
        )}
      </HStack>
      <VStack data-slot="room-stage" ref={stage} gap={0} minHeight={0}>
        {query.isError || !all.length ? (
          <Center height="100%">
            <VStack align="center" gap={3}>
              <Icon icon={MonitorPlay} />
              <Text color="secondary" role="status">
                {t(
                  query.isError ? 'unavailableView' : query.isPending ? 'loading' : 'waitingViews'
                )}
              </Text>
            </VStack>
          </Center>
        ) : (
          active &&
          bounds.width > 0 &&
          bounds.height > 0 && (
            <Grid
              columns={columns}
              data-slot="room-grid"
              gap={0}
              height="100%"
              rowHeight={Math.floor(bounds.height / rows)}
            >
              {tiles.map((view) => {
                const icon = view.kind === 'browser' ? Globe : AppWindow;
                const kind = t(view.kind === 'browser' ? 'browserView' : 'desktopView');
                const toggle = () => (current ? back() : setFocused(view.id));
                const label = t(current ? 'roomGrid' : 'roomExpand');
                return (
                  <VStack
                    key={view.id}
                    data-slot="room-tile"
                    minHeight={0}
                    gap={0}
                    onDoubleClick={(e) => {
                      if (e.target instanceof Element && !e.target.closest('button')) toggle();
                    }}
                  >
                    <VStack data-slot="room-surface" gap={0} minHeight={0}>
                      <Center data-slot="room-preview" data-focused={!!current} height="100%">
                        <Preview target="room" view={view} />
                      </Center>
                      <HStack
                        data-slot="room-caption"
                        paddingInline={2}
                        align="center"
                        justify="between"
                        gap={2}
                      >
                        <HStack align="center" gap={2}>
                          <Text weight="semibold" data-slot="room-name">
                            {view.name}
                          </Text>
                          <Icon icon={icon} />
                          <Text type="supporting" color="secondary">
                            {kind}
                          </Text>
                        </HStack>
                        <IconButton
                          size="sm"
                          variant="ghost"
                          label={`${label} · ${view.name} · ${kind}`}
                          tooltip={label}
                          icon={<Icon icon={current ? LayoutGrid : Expand} />}
                          onClick={toggle}
                        />
                      </HStack>
                    </VStack>
                  </VStack>
                );
              })}
            </Grid>
          )
        )}
      </VStack>
    </VStack>
  );
}
