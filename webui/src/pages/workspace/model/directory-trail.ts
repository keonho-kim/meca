// Purpose: Parse navigable server directory ancestors without conflating labels with server paths.
// Pattern: Pure file-navigation projection.
// Usage: The directory listing and folder tree navigate the same server paths.
// Related: webui/src/pages/workspace/ui/files/directory-breadcrumbs.tsx, webui/src/pages/workspace/ui/files/folder-dialog.tsx.
// Only a drive-qualified native path may use backslashes as separators.
// Backslashes in a relative Unix entry are valid filename characters.
export function directoryPath(path: string) {
  const drive = /^[a-zA-Z]:[\\/]/.test(path);
  const native = drive ? path.replaceAll('\\', '/') : path;
  const root = drive ? native.slice(0, 3) : native.startsWith('/') ? '/' : '.';
  const trimmed = native.replace(/\/+$/, '');
  const current = !trimmed || (drive && trimmed.length === 2) ? root : trimmed;
  return { current, root };
}

export function parentDirectory(path: string) {
  const { current, root } = directoryPath(path);
  if (current === root) return undefined;
  const slash = current.lastIndexOf('/');
  return slash < root.length ? root : current.slice(0, slash);
}

export function directoryTrail(path: string) {
  const { current, root } = directoryPath(path);
  const result: { label: string; path: string }[] = [];
  const absolute = root !== '.';
  let prefix = absolute ? root : '';
  const parts = (absolute ? current.slice(root.length) : current).split('/');
  for (const label of parts) {
    if (!label || label === '.') continue;
    if (prefix && !prefix.endsWith('/')) prefix += '/';
    prefix += label;
    result.push({ label, path: prefix });
  }
  return result;
}
