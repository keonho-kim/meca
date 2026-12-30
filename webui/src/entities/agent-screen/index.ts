// Purpose: Share a single read-only surface contract between the room and the viewer.
// Pattern: Entity public API.
// Usage: Workspace controls and the desktop-only gallery import this module.
// Related: webui/src/entities/agent-screen/ui/preview.tsx, internal/serverapi/ui_monitor.go.
export { openRoom, roomPreference, type Screens, screens } from '@/entities/agent-screen/api/views';
export { Preview } from '@/entities/agent-screen/ui/preview';
