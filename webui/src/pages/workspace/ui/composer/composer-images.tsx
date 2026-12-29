// Purpose: Present draft images as one native island and release every preview URL on removal.
// Pattern: Memoized attachment view with component-owned browser resources.
// Usage: Composer renders this above its text surface; originals remain only in transient input state.
// Related: webui/src/pages/workspace/model/store.ts, webui/src/pages/workspace/ui/composer/composer.tsx.
import { Carousel } from '@astryxdesign/core/Carousel';
import { useMediaQuery } from '@astryxdesign/core/hooks';
import { Icon } from '@astryxdesign/core/Icon';
import { IconButton } from '@astryxdesign/core/IconButton';
import { Overlay } from '@astryxdesign/core/Overlay';
import { Thumbnail } from '@astryxdesign/core/Thumbnail';
import { useQuery } from '@tanstack/react-query';
import { memo, useCallback, useEffect, useState } from 'react';
import { reportError } from '@/entities/server-session';
import { capabilitiesOptions } from '@/pages/workspace/api/queries';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { useLocale } from '@/shared/i18n';
import { imagePreview } from '@/shared/lib/image-preview';

const keys = new WeakMap<File, string>();
const ImagePreview = memo(function ImagePreview({
  file,
  occurrence,
  remove,
}: {
  file: File;
  occurrence: number;
  remove: (file: File, occurrence: number) => void;
}) {
  const t = useLocale();
  const touch = useMediaQuery('(hover: none), (pointer: coarse)');
  const [src, setSrc] = useState('');
  const caps = useQuery(capabilitiesOptions).data;
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!caps) return;
    const controller = new AbortController();
    let url: string | undefined;
    void imagePreview(file, caps, controller.signal)
      .then((blob) => {
        if (controller.signal.aborted) return;
        url = URL.createObjectURL(blob);
        setSrc(url);
      })
      .catch((error) => {
        if (!controller.signal.aborted) {
          setFailed(true);
          reportError(error);
        }
      });
    return () => {
      controller.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [file, caps]);
  return (
    <Overlay
      data-slot="composer-image"
      scrim={false}
      showOn={touch ? 'always' : 'hover-or-focus'}
      content={
        <IconButton
          label={`${file.name} ${t('remove')}`}
          variant="image-remove"
          size="sm"
          icon={<Icon icon="close" size="xsm" />}
          onClick={() => remove(file, occurrence)}
        />
      }
    >
      <Thumbnail
        src={src || undefined}
        label={file.name}
        alt={t('imagePreview')}
        isLoading={!src && !failed}
      />
    </Overlay>
  );
});
export const ComposerImages = memo(function ComposerImages({
  target,
  onEmpty,
}: {
  target: Target;
  onEmpty: () => void;
}) {
  const t = useLocale();
  const files = useWorkspaceStore((state) => state.inputs[targetKey(target)]?.files);
  const remove = useCallback(
    (file: File, occurrence: number) => {
      const state = useWorkspaceStore.getState();
      const current = state.inputs[targetKey(target)];
      if (!current) return;
      let seen = 0;
      const index = current.files.findIndex((value) => value === file && seen++ === occurrence);
      if (index < 0) return;
      const next = [...current.files.slice(0, index), ...current.files.slice(index + 1)];
      if (state.patchInput(target, { files: next }) && !next.length) onEmpty();
    },
    [target, onEmpty]
  );
  if (!files?.length) return null;
  const occurrences = new Map<File, number>();
  return (
    <Carousel aria-label={t('attachedImages')} gap={2} padding={3} hasSnap>
      {files.map((file) => {
        let key = keys.get(file);
        if (!key) {
          key = crypto.randomUUID();
          keys.set(file, key);
        }
        const occurrence = occurrences.get(file) ?? 0;
        occurrences.set(file, occurrence + 1);
        return (
          <ImagePreview
            key={`${key}:${occurrence}`}
            file={file}
            occurrence={occurrence}
            remove={remove}
          />
        );
      })}
    </Carousel>
  );
});
