// Purpose: Guide one explicitly requested template step at a time without starting a work VM.
// Pattern: Progressive disclosure from the provider's observed phase.
// Usage: Extensions mounts this only when the host reports a macOS VM installation.
// Related: internal/tools/desktop/vm/template_darwin.go, webui/src/pages/workspace/ui/settings/extensions.tsx.
import { Button } from '@astryxdesign/core/Button';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import { useState } from 'react';
import type { VMStatus, VMStep } from '@/pages/workspace/api/extensions';
import { useLocale } from '@/shared/i18n';

interface Props {
  vm: VMStatus;
  busy: boolean;
  onStep: (step: VMStep, key?: string) => void;
  refresh: () => void;
}

export function VMSetup({ vm, busy, onStep, refresh }: Props) {
  const t = useLocale();
  const [key, setKey] = useState('');
  if (vm.override) return <Text color="secondary">{t('vmOverride')}</Text>;
  const { enabled, phase } = vm;
  const broken = phase === 'broken' || phase === 'unavailable';
  const title = enabled
    ? 'vmEnabled'
    : phase === 'ready'
      ? 'vmReady'
      : phase === 'working'
        ? 'vmPreparing'
        : 'vmSetup';
  const ready = enabled || phase === 'ready';
  const enroll = phase === 'needs_setup';
  const access = phase === 'permission' || enroll;
  const running = access || phase === 'running';
  const refreshable = phase === 'working' || access;
  return (
    <VStack gap={2}>
      <Text role="status" weight="semibold">
        {t(title)}
      </Text>
      {broken ? (
        <Text>{t('vmBroken')}</Text>
      ) : ready ? (
        <Text>{t('vmExplain')}</Text>
      ) : phase === 'installed' ? (
        <Text>{t('vmIntro')}</Text>
      ) : phase === 'working' ? (
        <Text role="status">{t('vmWorking')}</Text>
      ) : running ? (
        <>
          {enroll && (
            <>
              <Text>{t('vmLogin')}</Text>
              <Text>
                <code>sh "/Volumes/My Shared Files/meca-setup.sh"</code>
              </Text>
            </>
          )}
          {access && <Text>{t('vmAccess')}</Text>}
          {enroll && (
            <TextInput
              type="password"
              label={t('vmKey')}
              autoComplete="off"
              value={key}
              onChange={setKey}
              isDisabled={busy}
            />
          )}
          {phase === 'running' && <Text>{t('vmVerified')}</Text>}
        </>
      ) : phase === 'stopped' ? (
        <Text>{t('vmOpenHelp')}</Text>
      ) : (
        <Text>{t('vmBroken')}</Text>
      )}
      <HStack align="center" wrap="wrap" gap={2}>
        {!enabled && phase === 'ready' && (
          <Button
            label={t('vmOpen')}
            variant="ghost"
            isDisabled={busy}
            onClick={() => onStep('open')}
          />
        )}
        {ready ? (
          <Button
            label={t(enabled ? 'vmDisable' : 'vmEnable')}
            isDisabled={busy}
            onClick={() => onStep(enabled ? 'disable' : 'enable')}
          />
        ) : (
          <>
            {phase === 'installed' && (
              <Button label={t('vmCreate')} isDisabled={busy} onClick={() => onStep('create')} />
            )}
            {phase === 'stopped' && (
              <Button label={t('vmOpen')} isDisabled={busy} onClick={() => onStep('open')} />
            )}
            {enroll && (
              <Button
                label={t('vmApprove')}
                isDisabled={busy || !/^[0-9a-f]{64}$/i.test(key.trim())}
                onClick={() => {
                  onStep('approve', key.trim());
                  setKey('');
                }}
              />
            )}
            {refreshable && (
              <Button variant="ghost" label={t('vmRefresh')} isDisabled={busy} onClick={refresh} />
            )}
            {running && (
              <Button
                variant={access ? 'ghost' : 'primary'}
                label={t('vmStop')}
                isDisabled={busy}
                onClick={() => onStep('stop')}
              />
            )}
          </>
        )}
      </HStack>
    </VStack>
  );
}
