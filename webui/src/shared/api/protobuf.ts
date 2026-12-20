// Purpose: Adapt generated binary messages to the application's existing JSON value contracts.
// Pattern: Typed transport boundary.
// Usage: HTTP and the live observer decode once, before the existing semantic validation.
// Related: api/meca/v1/state.proto, webui/src/shared/api/client.ts.
import { fromBinary, toJson } from '@bufbuild/protobuf';
import { ObserverBatchSchema, ReplySchema } from '@/shared/api/gen/meca/v1/state_pb';

export const binaryMedia = 'application/protobuf';

export function decodeBatch(data: ArrayBuffer) {
  return toJson(ObserverBatchSchema, fromBinary(ObserverBatchSchema, new Uint8Array(data)));
}

export function decodeReply(data: ArrayBuffer) {
  return toJson(ReplySchema, fromBinary(ReplySchema, new Uint8Array(data)));
}
