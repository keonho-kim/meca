// Purpose: Expose explicit native server authentication actions.
// Pattern: FSD feature public API.
// Usage: Connect and workspace pages use this feature.
// Related: webui/src/features/server-access/model/access.ts.

export { consumeLaunch } from '@/features/server-access/api/desktop';
export { authenticate } from '@/features/server-access/model/access';
export { useDesktopWindow, useRevealFile } from '@/features/server-access/model/desktop';
