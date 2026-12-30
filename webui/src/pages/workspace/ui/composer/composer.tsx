// Purpose: Compose commands, steering and immutable follow-ups with bounded image input.
// Pattern: Input controller over shared native actions.
// Usage: The workspace keeps this composer available in chat, files and skill views.
// Related: webui/src/pages/workspace/ui/composer/composer-actions.tsx, webui/src/pages/workspace/model/composer/execution.ts, webui/src/pages/workspace/model/files/file-references.ts.

import {
  ChatComposer,
  ChatComposerInput,
  type ChatComposerInputHandle,
  ChatSendButton,
} from '@astryxdesign/core/Chat';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import {
  lazy,
  type Ref,
  Suspense,
  useCallback,
  useEffect,
  useId,
  useImperativeHandle,
  useRef,
  useState,
} from 'react';
import { useComposerActions } from '@/pages/workspace/model/composer/use-composer-actions';
import { useComposerImages } from '@/pages/workspace/model/composer/use-composer-images';
import { useInputEdit } from '@/pages/workspace/model/composer/use-input-edit';
import { type Target, targetKey, useWorkspaceStore } from '@/pages/workspace/model/store';
import { chatWidth } from '@/pages/workspace/ui/chat/layout';
import { AttachmentMenu } from '@/pages/workspace/ui/composer/attachment-menu';
import { ComposerQueueAction } from '@/pages/workspace/ui/composer/composer-actions';
import { ComposerModel } from '@/pages/workspace/ui/composer/composer-model';
import { ComposerReferences } from '@/pages/workspace/ui/composer/composer-references';
import { ExecutionStatus } from '@/pages/workspace/ui/composer/execution-status';
import { Queue } from '@/pages/workspace/ui/composer/queue';
import { ComposerSendHint } from '@/pages/workspace/ui/composer/send-hint';
import { useComposerTriggers } from '@/pages/workspace/ui/composer/use-composer-triggers';
import { SkillPicker } from '@/pages/workspace/ui/skills/skill-picker';
import { useLocale } from '@/shared/i18n';
import { referenceToken } from '@/shared/ui/reference-token';

const MCPInput = lazy(() =>
  import('@/pages/workspace/ui/settings/mcp-input').then(({ MCPInput }) => ({ default: MCPInput }))
);
const ComposerPalette = lazy(() => import('@/pages/workspace/ui/composer/composer-palette'));
const ComposerImages = lazy(() =>
  import('@/pages/workspace/ui/composer/composer-images').then((module) => ({
    default: module.ComposerImages,
  }))
);

export type ComposerHandle = { insertSkill: (mention: string) => void };
export function Composer({
  target,
  showStatus,
  onCreated,
  ref,
}: {
  target: Target;
  showStatus: boolean;
  onCreated: (next: Target) => void;
  ref: Ref<ComposerHandle>;
}) {
  const t = useLocale();
  const {
    input,
    task,
    starting,
    hasInput,
    busy,
    mode,
    model,
    capabilities,
    submit,
    stop,
    chooseMode,
    chooseCommand,
  } = useComposerActions(target, onCreated);
  const showStop = !!task && !hasInput;
  const editor = useRef<ChatComposerInputHandle>(null);
  const inputEdit = useInputEdit(target);
  const insertSkill = (mention: string) => {
    editor.current?.focus();
    editor.current?.insertToken(referenceToken(`$${mention}`));
  };
  useImperativeHandle(ref, () => ({ insertSkill }), []);
  const focusInput = useCallback(() => editor.current?.focus(), []);
  const sendLabel = useId();
  const { triggers, commands } = useComposerTriggers(target.workspace);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [skillsOpen, setSkillsOpen] = useState(false);
  const previousPicker = useRef(false);
  useEffect(() => {
    const open = skillsOpen || paletteOpen;
    if (previousPicker.current && !open) editor.current?.focus();
    previousPicker.current = open;
  }, [skillsOpen, paletteOpen]);
  const [inputEpoch, setInputEpoch] = useState(0);
  const images = useComposerImages(target, capabilities, (name) => {
    const input = editor.current;
    if (!input) return;
    input.focus();
    input.insertText(` @${name}`);
    // Astryx insertText updates the value. Its trigger menu listens for input.
    document.activeElement?.dispatchEvent(new InputEvent('input', { bubbles: true }));
  });
  return (
    <VStack width={chatWidth} padding={4} gap={3} data-slot="composer-frame">
      <Text id={sendLabel} hidden>
        {t(showStop ? 'stop' : task ? 'steer' : 'send')}
      </Text>
      <Queue target={target} />
      {!!task?.directions?.length && (
        <Text role="status" type="supporting" color="secondary" maxLines={1}>
          {t('steerActive')} · {task.directions.length}　{task.directions.at(-1)?.preview}
        </Text>
      )}
      {task && (
        <Suspense fallback={null}>
          <MCPInput key={target.workspace} workspace={target.workspace} busy={false} />
        </Suspense>
      )}
      {!!input.files.length && (
        <Suspense fallback={null}>
          <ComposerImages target={target} onEmpty={focusInput} />
        </Suspense>
      )}
      <ChatComposer
        value={input.text}
        onChange={(text) => {
          if (!useWorkspaceStore.getState().patchInput(target, { text }, inputEdit.take()))
            setInputEpoch((value) => value + 1);
        }}
        onSubmit={() => {
          void submit();
        }}
        isDisabled={!target.workspace || starting || (busy && !target.session)}
        data-testid="composer"
        aria-keyshortcuts="Alt+V"
        onDragOver={images.onDragOver}
        onDrop={images.onDrop}
        onPasteCapture={images.onPasteCapture}
        onFocusCapture={images.onFocusCapture}
        onBlurCapture={images.onBlurCapture}
        input={
          <ChatComposerInput
            ref={inputEdit.attach}
            key={inputEpoch}
            handleRef={editor}
            label={t('input')}
            placeholder={t(mode === 'swarm' ? 'swarmPlaceholder' : 'placeholder')}
            triggers={triggers}
            debounceMs={0}
            hasHistory={false}
            onFiles={images.dropFiles}
            onKeyDown={(event) => {
              if (
                event.defaultPrevented ||
                event.nativeEvent.isComposing ||
                event.nativeEvent.keyCode === 229
              )
                return;
              if (
                (event.ctrlKey || event.metaKey) &&
                !event.altKey &&
                !event.shiftKey &&
                event.key.toLowerCase() === 'k'
              ) {
                event.preventDefault();
                if (!busy && target.workspace) setPaletteOpen(true);
                return;
              }
              if (event.key === 'Enter' && !event.shiftKey) {
                event.preventDefault();
                void submit(event.ctrlKey || event.metaKey);
              }
            }}
          />
        }
        headerActions={
          input.paths.length ? (
            <ComposerReferences paths={input.paths} target={target} />
          ) : undefined
        }
        footerActions={
          <HStack gap={1}>
            <AttachmentMenu
              disabled={!target.workspace || busy}
              mode={mode}
              running={!!task}
              chooseMode={chooseMode}
              attach={images.attach}
              openSkills={() => setSkillsOpen(true)}
              openPalette={() => setPaletteOpen(true)}
              maxFiles={capabilities?.inputImages ?? 8}
              maxSize={Number(capabilities?.imageBytes ?? 67108864)}
            />
            <ComposerModel target={target} model={model} disabled={busy || !target.workspace} />
          </HStack>
        }
        sendActions={
          task ? <ComposerQueueAction disabled={busy || !hasInput} submit={submit} /> : undefined
        }
        sendButton={
          <Tooltip content={showStop ? t('stop') : <ComposerSendHint />}>
            <ChatSendButton
              aria-labelledby={sendLabel}
              isStopShown={showStop}
              isDisabled={
                busy || !target.workspace || (showStop ? task.status === 'canceling' : !hasInput)
              }
              onSend={() => {
                void submit();
              }}
              onStop={stop}
            />
          </Tooltip>
        }
      />
      {showStatus && <ExecutionStatus target={target} />}
      {paletteOpen && (
        <Suspense fallback={null}>
          <ComposerPalette
            key={targetKey(target)}
            workspace={target.workspace}
            insert={(text, skill) => {
              if (skill) insertSkill(skill);
              editor.current?.insertText(`${skill ? ' ' : ''}${text} `);
            }}
            commands={commands}
            close={() => setPaletteOpen(false)}
            select={(id) => {
              if (id.startsWith('$')) {
                insertSkill(id.slice(1));
                return;
              }
              void chooseCommand(id);
            }}
          />
        </Suspense>
      )}
      {skillsOpen && (
        <SkillPicker
          target={target}
          onInsert={insertSkill}
          close={() => {
            setSkillsOpen(false);
          }}
        />
      )}
    </VStack>
  );
}
