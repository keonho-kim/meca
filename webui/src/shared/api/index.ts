// Purpose: Expose the native HTTP transport and generated JSON contracts.
// Pattern: FSD shared API public entry.
// Usage: Features, entities and workspace code import transport contracts here.
// Related: webui/src/shared/api/client.ts, api/meca/v1.

export { requestAccessAllowed, setRequestAccess } from '@/shared/api/access-lifetime';
export {
  call,
  cancelTask,
  imageURL,
  loadThumbnail,
  releaseUpload,
  upload,
} from '@/shared/api/client';
export type {
  EditorDocumentJson,
  FileMutationJson,
  FileMutationResultJson,
  WorkspaceJson,
} from '@/shared/api/gen/meca/v1/application_pb';
export type { CommandJson, DetailRequestJson } from '@/shared/api/gen/meca/v1/control_pb';
export type {
  NoticeJson,
  RunCompletionJson,
  StatisticsJson,
  TeamContributionJson,
  TranscriptMessageJson,
} from '@/shared/api/gen/meca/v1/events_pb';
export type { HistoryMatchJson, SessionJson } from '@/shared/api/gen/meca/v1/state_pb';
export type {
  CapabilitiesJson,
  ModelCandidateJson,
  ProviderJson,
  TaskJson,
} from '@/shared/api/gen/meca/v1/workspace_pb';
export { nativeRequest, readNativeJSON } from '@/shared/api/http';
export { decodeBatch } from '@/shared/api/protobuf';
export { queries } from '@/shared/api/query-client';
export { browserSession } from '@/shared/api/session';
export { parseNotification } from '@/shared/api/transcript';

export type {
  AssignmentState,
  EventJson,
  HistoryItemJson,
  HistoryPageJson,
  ReplyJson,
  SnapshotJson,
} from '@/shared/api/transcript-contract';
