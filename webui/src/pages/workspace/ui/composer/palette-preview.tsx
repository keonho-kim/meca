// Purpose: Preview one skill reference or MCP identifier before inserting a draft reference.
// Pattern: Paged, read-only dialog.
// Usage: ComposerPalette keeps the originating list mounted in its query cache.
// Related: webui/src/pages/workspace/model/composer/palette.ts, webui/src/pages/workspace/ui/composer/composer-palette.tsx.
import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { ScrollableArea } from '@astryxdesign/core/ScrollableArea';
import { Text } from '@astryxdesign/core/Text';
import { useQuery } from '@tanstack/react-query';
import { lazy, Suspense, useState } from 'react';
import type { Destination } from '@/pages/workspace/model/composer/palette';
import { skillPath } from '@/pages/workspace/model/composer/skill-path';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

const ReferenceMarkdown = lazy(() =>
  import('@/shared/ui/markdown').then(({ MarkdownText }) => ({ default: MarkdownText }))
);

export function PalettePreview({
  workspace,
  value,
  back,
  follow,
  insert,
}: {
  workspace: string;
  value: Extract<Destination, { kind: 'reference' | 'capability' }>;
  back: () => void;
  follow: (next: Extract<Destination, { kind: 'reference' }>) => void;
  insert: (text: string, skill?: string) => void;
}) {
  const t = useLocale();
  const [offsets, setOffsets] = useState(['0']);
  const [revision, setRevision] = useState('');
  const offset = offsets.at(-1) ?? '0';
  const file = value.kind === 'reference' ? value : undefined;
  const page = useQuery({
    queryKey: ['palette-file', workspace, file?.skill, file?.path, offset, revision],
    enabled: !!file,
    gcTime: 0,
    retry: false,
    queryFn: async ({ signal }) =>
      file
        ? (
            await call(
              workspace,
              {
                readSkillFile: {
                  id: file.skill,
                  path: file.path,
                  offset,
                  limit: 32768,
                  revision: offset === '0' ? undefined : revision,
                },
              },
              signal
            )
          ).skillFile
        : null,
  });
  const title = value.kind === 'reference' ? value.path : value.name;
  const next = page.data?.nextOffset;
  return (
    <Dialog
      isOpen
      width={640}
      purpose="info"
      onOpenChange={(open) => {
        if (!open) back();
      }}
    >
      <DialogHeader title={title} onOpenChange={back} />
      <VStack gap={3} padding={4}>
        {page.error ? <Banner status="error" title={t('readError')} /> : null}
        <ScrollableArea label={t('preview')} height="min(40dvh, 24rem)">
          {value.kind === 'capability' ? (
            <VStack gap={2}>
              <Text weight="semibold">{value.mention}</Text>
              <Text>{value.description}</Text>
            </VStack>
          ) : page.data && !page.data.binary && /\.mdx?$/i.test(value.path) ? (
            <Suspense fallback={<Text>{t('loading')}</Text>}>
              <ReferenceMarkdown
                key={offset}
                onReference={(href) => {
                  const path = skillPath(href, value.path);
                  if (path && path !== value.path) follow({ ...value, path });
                }}
                text={(page.data.text ?? '').replace(/^<!-- (?:keywords|uses): .*? -->\r?$/gm, '')}
              />
            </Suspense>
          ) : (
            <Text data-content="literal">
              {page.isFetching
                ? t('loading')
                : page.data?.binary
                  ? page.data.mediaType
                  : page.data?.text}
            </Text>
          )}
        </ScrollableArea>
        <HStack align="center" gap={2} wrap="wrap">
          <Button label={t('back')} variant="ghost" onClick={back} />
          {offsets.length > 1 && (
            <Button
              label={t('pagePrevious')}
              variant="ghost"
              onClick={() => setOffsets((old) => old.slice(0, -1))}
            />
          )}
          {next &&
            Number(next) > Number(offset) &&
            Number(next) < Number(page.data?.totalBytes) && (
              <Button
                label={t('pageNext')}
                onClick={() => {
                  setRevision(page.data?.revision ?? '');
                  setOffsets((old) => [...old, next]);
                }}
              />
            )}
          {value.kind === 'capability' ? (
            <Button label={t('insertDraft')} onClick={() => insert(value.mention)} />
          ) : (
            <Button
              label={t('insertReference')}
              isDisabled={!page.data}
              onClick={() => insert(value.path, value.skill)}
            />
          )}
        </HStack>
      </VStack>
    </Dialog>
  );
}
