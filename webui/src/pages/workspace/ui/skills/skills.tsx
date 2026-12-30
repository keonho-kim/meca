// Purpose: Read skill documents and references, and insert selected mentions into the current draft.
// Pattern: List/detail work area over a bounded metadata list.
// Usage: !skills, navigation and the composer's skill dialog share this browser.
// Related: webui/src/pages/workspace/ui/skills/skill-list.tsx, webui/src/pages/workspace/ui/skills/skill-picker.tsx, api/meca/v1/skills.proto.

import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Center } from '@astryxdesign/core/Center';
import { EmptyState } from '@astryxdesign/core/EmptyState';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { HStack, Layout, LayoutContent, LayoutPanel, VStack } from '@astryxdesign/core/Layout';
import { Spinner } from '@astryxdesign/core/Spinner';
import { Text } from '@astryxdesign/core/Text';
import { Toolbar } from '@astryxdesign/core/Toolbar';
import { useQuery } from '@tanstack/react-query';
import { ArrowLeft, BookOpen, Plus } from 'lucide-react';
import { lazy, Suspense, useState } from 'react';
import { skillPath } from '@/pages/workspace/model/composer/skill-path';
import type { Target } from '@/pages/workspace/model/store';
import { PanelHeading } from '@/pages/workspace/ui/panel-heading';
import { SkillList, useSkillCatalog } from '@/pages/workspace/ui/skills/skill-list';
import { call } from '@/shared/api';
import { useLocale } from '@/shared/i18n';

const MarkdownText = lazy(() =>
  import('@/shared/ui/markdown').then(({ MarkdownText }) => ({ default: MarkdownText }))
);

export default function Skills({
  target,
  onInsert,
}: {
  target: Target;
  onInsert: (mention: string) => void;
}) {
  const t = useLocale(),
    [id, setId] = useState('');
  const compact = useMediaQuery('(max-width: 1024px)');
  const [query, search] = useState('');
  const catalog = useSkillCatalog(target.workspace, query);
  const preview = catalog.visible[0];
  const insert = (mention: string) => {
    if (!mention || !target.workspace) return;
    onInsert(mention);
  };
  const [file, setFile] = useState(''),
    [offsets, setOffsets] = useState(['0']),
    [revision, setRevision] = useState('');
  const offset = offsets.at(-1) ?? '0';
  const document = useQuery({
    queryKey: ['skill', target.workspace, id],
    enabled: !!id,
    queryFn: async ({ signal }) =>
      (await call(target.workspace, { getSkill: { id } }, signal)).skill,
  });
  const reference = useQuery({
    queryKey: ['skill-file', target.workspace, id, file, offset, revision],
    enabled: !!id && !!file,
    gcTime: 0,
    queryFn: async ({ signal }) =>
      (
        await call(
          target.workspace,
          {
            readSkillFile: {
              id,
              path: file,
              offset,
              limit: 65536,
              ...(offset === '0' ? {} : { revision }),
            },
          },
          signal
        )
      ).skillFile,
  });
  const select = (id: string) => {
    setId(id);
    setFile('');
  };
  const mention = id || preview?.id || '';
  const insertButton = (
    <Button
      label={t('insertSkill')}
      isDisabled={!target.workspace || !mention}
      icon={<Icon icon={Plus} />}
      onClick={() => insert(mention)}
    />
  );
  const list = (
    <SkillList
      target={target}
      catalog={catalog}
      id={id}
      query={query}
      search={search}
      onSelect={select}
      onInsert={insert}
    />
  );
  return (
    <Layout
      data-testid="skills-workspace"
      data-enter="pane"
      height="fill"
      padding={0}
      start={
        !compact ? (
          <LayoutPanel width={320} padding={0}>
            {list}
          </LayoutPanel>
        ) : undefined
      }
      header={
        compact && id ? (
          <Toolbar
            label={t('skills')}
            startContent={
              <Button
                label={t('backToSkills')}
                variant="ghost"
                icon={<Icon icon={ArrowLeft} />}
                onClick={() => select('')}
              />
            }
          />
        ) : undefined
      }
      content={
        compact && !id ? (
          <LayoutContent padding={0}>{list}</LayoutContent>
        ) : (
          <LayoutContent data-testid="skill-document" padding={compact ? 3 : 5}>
            {document.data ? (
              <VStack gap={6}>
                <HStack
                  data-testid="document-toolbar"
                  gap={2}
                  align="center"
                  justify="between"
                  wrap="wrap"
                >
                  <VStack gap={1} data-slot="document-title">
                    <PanelHeading title={document.data.skill?.name ?? id} />
                    <Text type="supporting" color="secondary" data-content="inline-value">
                      {t('source')} · {document.data.skill?.source}
                    </Text>
                  </VStack>
                  {insertButton}
                </HStack>
                {reference.error && <Banner status="error" title={t('readError')} />}
                {(document.isFetching || reference.isFetching) && <Spinner label={t('loading')} />}
                {file && (
                  <HStack gap={3}>
                    <IconButton
                      label={document.data.skill?.name ?? id}
                      variant="ghost"
                      icon={<Icon icon={ArrowLeft} />}
                      onClick={() => {
                        setFile('');
                        setOffsets(['0']);
                      }}
                    />
                    <Text type="supporting" data-content="path">
                      {file}
                    </Text>
                  </HStack>
                )}
                {file && reference.data?.binary ? (
                  <Text data-content="inline-value">
                    {t('readonly')} · {reference.data.mediaType}
                  </Text>
                ) : (
                  <Suspense fallback={<Spinner label={t('loading')} />}>
                    <MarkdownText
                      key={file ? `${file}/${offset}` : id}
                      text={(file ? reference.data?.text : document.data.body) ?? ''}
                      onReference={(href) => {
                        const path = skillPath(href, file);
                        if (!path) return;
                        setFile(path);
                        setOffsets(['0']);
                        setRevision('');
                      }}
                    />
                  </Suspense>
                )}
                {file && (
                  <HStack gap={2} justify="end" align="center" wrap="wrap">
                    <Text type="supporting">
                      {offset} {t('bytes')}
                    </Text>
                    <Button
                      label={t('pagePrevious')}
                      isDisabled={offsets.length === 1}
                      onClick={() => setOffsets((pages) => pages.slice(0, -1))}
                    />
                    <Button
                      label={t('pageNext')}
                      isDisabled={
                        !reference.data?.nextOffset ||
                        Number(reference.data.nextOffset) >= Number(reference.data.totalBytes ?? 0)
                      }
                      onClick={() => {
                        const next = reference.data?.nextOffset;
                        if (!next) return;
                        setOffsets((pages) => [...pages, next]);
                        setRevision(reference.data?.revision ?? '');
                      }}
                    />
                  </HStack>
                )}
              </VStack>
            ) : document.error || catalog.list.error ? (
              <Banner status="error" title={t('readError')} />
            ) : document.isFetching || catalog.list.isPending ? (
              <Spinner label={t('loading')} />
            ) : preview?.id ? (
              <Center minHeight="100%">
                <VStack gap={4} width="100%" maxWidth="34rem">
                  <PanelHeading title={t('preview')} />
                  <VStack gap={1}>
                    <Text as="h3" type="large" weight="semibold" data-content="inline-value">
                      {preview.name}
                    </Text>
                    <Text type="supporting" color="secondary" data-content="inline-value">
                      ${preview.id}
                    </Text>
                  </VStack>
                  <Text data-content="inline-value">{preview.description}</Text>
                  <HStack gap={2} wrap="wrap">
                    <Button
                      label={t('open')}
                      variant="primary"
                      icon={<Icon icon={BookOpen} />}
                      onClick={() => select(preview.id ?? '')}
                    />
                    {insertButton}
                  </HStack>
                </VStack>
              </Center>
            ) : (
              <EmptyState title={t('noSkills')} />
            )}
          </LayoutContent>
        )
      }
    />
  );
}
