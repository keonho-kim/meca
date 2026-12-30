// Purpose: Change automatic opening of the desktop gallery for new or active work.
// Pattern: Native-only immediate setting shared by execution and extension preferences.
// Usage: The active settings section mounts this control inside the native app.
// Related: webui/src/entities/agent-screen/api/views.ts, internal/desktop/monitor/room.go.
import { Switch } from '@astryxdesign/core/Switch';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { roomPreference } from '@/entities/agent-screen';
import { reportError, useServerSession } from '@/entities/server-session';
import { useLocale } from '@/shared/i18n';

const queryKey = ['native', 'monitoring-room'] as const;
export function MonitorPreference() {
  const native = useServerSession((s) => s.desktopTheme !== null && s.views);
  const t = useLocale();
  const client = useQueryClient();
  const state = useQuery({
    queryKey,
    queryFn: ({ signal }) => roomPreference(signal),
    enabled: native,
    retry: false,
    refetchOnWindowFocus: 'always',
    refetchOnMount: 'always',
  });
  const update = useMutation({
    mutationFn: (enabled: boolean) => roomPreference(undefined, enabled),
    retry: false,
    onError: reportError,
    onSuccess: async (enabled) => {
      await client.cancelQueries({ queryKey });
      client.setQueryData(queryKey, enabled);
    },
  });
  if (!native || state.data === undefined) return null;
  return (
    <Switch
      label={t('roomAuto')}
      description={t('roomAutoHelp')}
      value={state.data}
      isDisabled={state.isFetching || update.isPending}
      isLoading={update.isPending}
      onChange={(enabled) => update.mutate(enabled)}
    />
  );
}
