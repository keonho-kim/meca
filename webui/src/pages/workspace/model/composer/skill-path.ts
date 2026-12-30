// Purpose: Resolve local Markdown references within one skill directory.
// Pattern: Simple Module.
// Usage: The skill browser and palette pass the current skill-relative file as the base.
// Related: webui/src/pages/workspace/model/composer/palette.ts, webui/src/pages/workspace/ui/skills/skills.tsx.
export function skillPath(href: string, base = ''): string | undefined {
  let path: string;
  try {
    path = decodeURIComponent(href.split(/[?#]/, 1)[0] ?? '');
  } catch {
    return;
  }
  if (!path || /^(?:[a-z][\w+.-]*:|\/)/i.test(path) || path.includes('\\') || /\p{Cc}/u.test(path))
    return;
  const parts = base.split('/').slice(0, -1);
  for (const part of path.split('/')) {
    if (!part || part === '.') continue;
    if (part === '..') {
      if (!parts.length) return;
      parts.pop();
    } else parts.push(part);
  }
  return parts.join('/') || undefined;
}
