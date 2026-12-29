// Purpose: Compose commands, steering and immutable follow-ups with bounded image input.
// Pattern: Input controller over shared native actions.
// Usage: The workspace keeps this composer available in chat, files and skill views.
// Related: webui/src/pages/workspace/ui/composer/composer-actions.tsx, webui/src/pages/workspace/model/execution.ts, webui/src/pages/workspace/model/file-references.ts.

import {
  ChatComposer,
  ChatComposerInput,
  type ChatComposerInputHandle,
  ChatSendButton,
} from '@astryxdesign/core/Chat';
import { HStack, VStack } from '@astryxdesign/core/Layout';
import { Text } from '@astryxdesign/core/Text';
import { Tooltip } from '@astryxdesign/core/Tooltip';
import { useQuery } from '@tanstack/react-query';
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
import { reportError } from '@/entities/server-session';
import { savePreferences } from '@/pages/workspace/api/execution-state';
import {
  capabilitiesOptions,
  defaultModelOptions,
  stateOptions,
} from '@/pages/workspace/api/queries';
import {
  command,
  executionMode,
  modeSettings,
  settings,
  view,
} from '@/pages/workspace/model/commands';
import { send } from '@/pages/workspace/model/execution';
import { waitSelections } from '@/pages/workspace/model/reference-queue';
import {
  emptyInput,
  type Target,
  targetKey,
  useWorkspaceStore,
} from '@/pages/workspace/model/store';
import { admitSubmission } from '@/pages/workspace/model/submission-limits';
import { activeTask } from '@/pages/workspace/model/task-state';
import { useComposerImages } from '@/pages/workspace/model/use-composer-images';
import { useComposerSession } from '@/pages/workspace/model/use-composer-session';
import { useInputEdit } from '@/pages/workspace/model/use-input-edit';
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
import { cancelTask } from '@/shared/api';
import { useLocale } from '@/shared/i18n';
import { failure } from '@/shared/lib/errors';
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
  const prepareSession = useComposerSession(target, onCreated);
  const t = useLocale(),
    input = useWorkspaceStore((s) => s.inputs[targetKey(target)]) ?? emptyInput();
  const task = useWorkspaceStore((state) => activeTask(target, state.tasks));
  const starting = useWorkspaceStore((s) => !!s.startingSessions?.has(targetKey(target)));
  const hasInput = !!(input.text.trim() || input.files.length);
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
  const [submitting, setBusy] = useState(false);
  const busy = submitting || starting;
  const [inputEpoch, setInputEpoch] = useState(0);
  const state = useQuery({
    ...stateOptions(target),
    enabled: !!target.session,
    select: ({ model, swarm, team }) => ({ model, swarm, team }),
  });
  const defaultModel = useQuery({ ...defaultModelOptions, enabled: !target.session });
  const capabilities = useQuery(capabilitiesOptions);
  const submit = async (reserve = false) => {
    if (busy || !target.workspace || !hasInput) return;
    setBusy(true);
    try {
      if (input.text.trimStart().startsWith('!')) {
        const commandTarget = await command(target, input.text, prepareSession);
        if (commandTarget) {
          const store = useWorkspaceStore.getState();
          if (store.inputs[targetKey(commandTarget)]?.text === input.text)
            store.patchInput(commandTarget, { text: '' });
        }
      } else {
        if (useWorkspaceStore.getState().fileDirty) throw failure('draft_changed');
        if (!(target.session ? state.data : defaultModel.data)?.model?.model) {
          settings('model', target);
          return;
        }
        await waitSelections(target);
        const captured = useWorkspaceStore.getState().inputs[targetKey(target)] ?? input;
        if (!capabilities.data) throw failure('invalid_response');
        await admitSubmission(captured, capabilities.data);
        const destination = await prepareSession(true);
        try {
          if (await send(destination, captured, reserve)) view('chat');
        } finally {
          const store = useWorkspaceStore.getState();
          if (!target.session && store.startingSessions) {
            const startingSessions = new Set(store.startingSessions);
            startingSessions.delete(targetKey(destination));
            store.set({ startingSessions });
          }
        }
      }
    } catch (error) {
      reportError(error);
    } finally {
      setBusy(false);
    }
  };
  const images = useComposerImages(target, capabilities.data, (name) => {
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
            placeholder={t(state.data?.swarm ? 'swarmPlaceholder' : 'placeholder')}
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
              mode={executionMode(state.data)}
              running={!!task}
              chooseMode={async (mode) => {
                if (busy || mode === executionMode(state.data)) return;
                setBusy(true);
                try {
                  await savePreferences(await prepareSession(), modeSettings(mode));
                } catch (error) {
                  reportError(error);
                } finally {
                  setBusy(false);
                }
              }}
              attach={images.attach}
              openSkills={() => setSkillsOpen(true)}
              openPalette={() => setPaletteOpen(true)}
              maxFiles={capabilities.data?.inputImages ?? 8}
              maxSize={Number(capabilities.data?.imageBytes ?? 67108864)}
            />
            <ComposerModel
              target={target}
              model={(target.session ? state.data : defaultModel.data)?.model?.model}
              disabled={busy || !target.workspace}
            />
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
              onStop={() => {
                if (!task || busy) return;
                setBusy(true);
                void cancelTask(target.workspace, task.id)
                  .catch(reportError)
                  .finally(() => setBusy(false));
              }}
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
              setBusy(true);
              void command(target, id, prepareSession)
                .catch(reportError)
                .finally(() => setBusy(false));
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
