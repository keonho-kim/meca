// Purpose: Read the host's ordered extension catalog and send explicit local operations.
// Pattern: Authenticated native commands with path-free responses.
// Usage: The app uses the same inventory for the first offer and Settings.
// Related: internal/serverapi/ui_extensions.go, internal/commands/extensions/catalog.go.
import { nativeRequest, readNativeJSON } from '@/shared/api';
import { type CopyKey, isCopyKey } from '@/shared/i18n';
import { failure } from '@/shared/lib/errors';

const states = [
  'installed',
  'missing',
  'disabled',
  'permission',
  'dependencies',
  'unavailable',
] as const;
type Item = {
  id: string;
  label: string;
  description: CopyKey;
  state: (typeof states)[number];
  requires?: string;
  experimental?: boolean;
};
export type VMStatus = { phase: string; enabled: boolean; override?: boolean };
export type VMStep = 'create' | 'open' | 'approve' | 'stop' | 'enable' | 'disable';
type Result = {
  items: Item[];
  vm?: VMStatus;
  offer?: boolean;
  screenPermission?: boolean;
  busy?: boolean;
  failed?: string[];
};
export type ExtensionAction =
  | { action: 'status' | 'welcome' | 'guide' }
  | { action: 'install'; names: string[] }
  | { action: 'vm'; step: VMStep };

function catalog(items: unknown): items is Item[] {
  if (!Array.isArray(items) || !items.length) return false;
  const ids = new Set<string>();
  for (const item of items) {
    if (
      !item ||
      typeof item.id !== 'string' ||
      !item.id ||
      ids.has(item.id) ||
      typeof item.label !== 'string' ||
      typeof item.description !== 'string' ||
      !isCopyKey(item.description) ||
      !states.some((v) => v === item.state) ||
      (item.requires !== undefined && !ids.has(item.requires)) ||
      (item.experimental !== undefined && typeof item.experimental !== 'boolean')
    )
      return false;
    ids.add(item.id);
  }
  return true;
}

export async function extensions(
  request: ExtensionAction,
  signal?: AbortSignal,
  key?: string
): Promise<Result> {
  const response = await nativeRequest('/v1/ui/extensions', {
    method: 'POST',
    json: key ? { ...request, key } : request,
    signal,
  });
  if (!response.ok) throw failure('network');
  const data = await readNativeJSON(response, signal);
  if (!data || typeof data !== 'object' || !('items' in data) || !catalog(data.items))
    throw failure('invalid_response');
  const items = data.items;
  if (
    ('failed' in data &&
      (!Array.isArray(data.failed) ||
        data.failed.some((name) => !items.some((item) => item.id === name)))) ||
    ('offer' in data && typeof data.offer !== 'boolean') ||
    ('screenPermission' in data && typeof data.screenPermission !== 'boolean') ||
    ('busy' in data && typeof data.busy !== 'boolean') ||
    ('vm' in data &&
      (!data.vm ||
        typeof data.vm !== 'object' ||
        !('phase' in data.vm) ||
        typeof data.vm.phase !== 'string' ||
        !('enabled' in data.vm) ||
        typeof data.vm.enabled !== 'boolean' ||
        ('override' in data.vm && typeof data.vm.override !== 'boolean')))
  )
    throw failure('invalid_response');
  return data as Result;
}
