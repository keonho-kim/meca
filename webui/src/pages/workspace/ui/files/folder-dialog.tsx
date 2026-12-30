// Purpose: Select one folder from the current branch for navigation or a revision-bound move.
// Pattern: Paged Astryx TreeList with one cancellable directory query.
// Usage: Files and EntryDialog open the picker on demand.
// Related: webui/src/pages/workspace/ui/files/entry-dialog.tsx, webui/src/pages/workspace/ui/files/directory-column.tsx.
import { Banner } from '@astryxdesign/core/Banner';
import { Button } from '@astryxdesign/core/Button';
import { Dialog, DialogHeader } from '@astryxdesign/core/Dialog';
import { Icon } from '@astryxdesign/core/Icon';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { ScrollableArea } from '@astryxdesign/core/ScrollableArea';
import { StackItem } from '@astryxdesign/core/Stack';
import { Text } from '@astryxdesign/core/Text';
import { TextInput } from '@astryxdesign/core/TextInput';
import { TreeList, type TreeListItemData } from '@astryxdesign/core/TreeList';
import { useQuery } from '@tanstack/react-query';
import { Folder } from 'lucide-react';
import { useState } from 'react';
import { directoryPageSize, folderPage } from '@/pages/workspace/api/directory';
import {
  directoryPath,
  directoryTrail,
  parentDirectory,
} from '@/pages/workspace/model/files/directory-trail';
import { useWorkspaceStore } from '@/pages/workspace/model/store';
import type { DirectoryEntry } from '@/pages/workspace/ui/files/entry-row';
import { useLocale } from '@/shared/i18n';
import { describeError } from '@/shared/lib/errors';

const visibleFolders = 50;

export default function FolderDialog({
  initial,
  entry,
  close,
  submit,
}: {
  initial: string;
  entry?: DirectoryEntry;
  close: () => void;
  submit: (folder: string) => void;
}) {
  const t = useLocale(),
    workspace = useWorkspaceStore((s) => s.selection.workspace);
  const [path, setPath] = useState(initial),
    [input, setInput] = useState(initial),
    [offset, setOffset] = useState(0),
    [windowIndex, setWindowIndex] = useState(0),
    [revision, setRevision] = useState('');
  const folder = useQuery({
    queryKey: ['folder-tree', workspace, path, offset, offset ? revision : ''],
    gcTime: 0,
    queryFn: ({ signal }) =>
      folderPage(workspace, path, { offset, revision: offset ? revision : '' }, signal),
  });
  const navigate = (next: string) => {
    setPath(next);
    setInput(next);
    setOffset(0);
    setWindowIndex(0);
    setRevision('');
  };
  const { current, root } = directoryPath(folder.data?.path || path);
  const title = entry ? t('moveEntry') : t('folderTree');
  const blocked = (value: string) =>
    !!entry && (value === entry.path || value.startsWith(`${entry.path}/`));
  const folders: TreeListItemData[] = [];
  const children = folder.data?.items?.filter((item) => item.directory && item.name) ?? [];
  const lastWindow = Math.max(0, Math.ceil(children.length / visibleFolders) - 1);
  const index = Math.min(lastWindow, windowIndex);
  for (const item of children.slice(index * visibleFolders, (index + 1) * visibleFolders)) {
    if (!item.name) continue;
    const next = `${current.replace(/\/$/, '')}/${item.name}`.replace(/^\.\//, '');
    folders.push({
      id: next,
      label: item.name,
      startContent: <Icon icon={Folder} />,
      isDisabled: blocked(next),
      onClick: () => navigate(next),
    });
  }
  const parent = parentDirectory(current);
  const trail = [{ path: root, label: root }, ...directoryTrail(current)];
  // Keep deep paths usable on small screens. The parent and path controls reach earlier ancestors.
  const items = trail.slice(-5).reduceRight<TreeListItemData[]>(
    (children, node) => [
      {
        id: node.path,
        label: node.label,
        isExpanded: true,
        isSelected: node.path === current,
        onClick: () => navigate(node.path),
        children: children.length ? children : undefined,
      },
    ],
    folders
  );
  return (
    <Dialog
      isOpen
      width={640}
      maxHeight="92dvh"
      padding={4}
      purpose="form"
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <DialogHeader title={title} subtitle={entry?.name ?? t('moveHelp')} onOpenChange={close} />
      <VStack gap={3} paddingBlockStart={3}>
        <HStack
          align="end"
          as="form"
          gap={3}
          onSubmit={(event) => {
            event.preventDefault();
            if (input.trim()) navigate(input.trim());
          }}
        >
          <StackItem size="fill">
            <TextInput
              label={t(entry ? 'moveDestination' : 'path')}
              value={input}
              onChange={setInput}
            />
          </StackItem>
          <Button type="submit" label={t('openFolder')} />
        </HStack>
        {folder.error && (
          <>
            <Banner status="error" title={describeError(folder.error, t)} />
            <Button
              label={t('retry')}
              onClick={() => {
                if (offset) navigate(path);
                else void folder.refetch();
              }}
            />
          </>
        )}
        <HStack gap={2} align="center">
          <Button
            variant="ghost"
            label={t('parent')}
            isDisabled={!parent}
            onClick={() => {
              if (parent) navigate(parent);
            }}
          />
          <StackItem size="fill">
            <Text type="supporting" maxLines={1} hasTruncateTooltip>
              {current}
            </Text>
          </StackItem>
        </HStack>
        <ScrollableArea
          key={JSON.stringify([path, offset, index])}
          label={title}
          height="clamp(8rem, 34dvh, 20rem)"
        >
          <TreeList aria-label={title} items={items} density="compact" />
        </ScrollableArea>
        {(offset > 0 || lastWindow > 0 || folder.data?.more) && (
          <HStack gap={2} justify="end">
            <Button
              label={t('pagePrevious')}
              isDisabled={(offset === 0 && index === 0) || !folder.isSuccess || folder.isFetching}
              onClick={() => {
                if (index > 0) return setWindowIndex(index - 1);
                setWindowIndex(Number.MAX_SAFE_INTEGER);
                setOffset(Math.max(0, offset - directoryPageSize));
              }}
            />
            <Button
              label={t('pageNext')}
              isDisabled={(index === lastWindow && !folder.data?.more) || folder.isFetching}
              onClick={() => {
                if (index < lastWindow) return setWindowIndex(index + 1);
                setWindowIndex(0);
                setRevision(folder.data?.revision ?? '');
                setOffset(folder.data?.nextOffset ?? offset);
              }}
            />
          </HStack>
        )}
        <HStack gap={2} justify="end">
          <Button label={t('cancel')} onClick={close} />
          <Button
            label={t(entry ? 'moveEntry' : 'selectFolder')}
            variant="primary"
            isDisabled={
              !folder.isSuccess || folder.isFetching || blocked(current) || input !== path
            }
            onClick={() => submit(current)}
          />
        </HStack>
      </VStack>
    </Dialog>
  );
}
