// Purpose: Preserve failure identity and localize browser-owned feedback at presentation time.
// Pattern: Error boundary with an app-catalog presentation adapter.
// Usage: Async owners retain captured errors; views format them with the current translator.
// Related: webui/src/shared/i18n/messages/en.json, webui/src/shared/api/reply.ts.
import english from '@/shared/i18n/messages/en.json';

type ErrorKey = Extract<keyof typeof english, `error_${string}`>;
export type ErrorCode = ErrorKey extends `error_${infer Code}` ? Code : never;
export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly rejected = false
  ) {
    super(message);
    this.name = 'MecaError';
  }
}
export function failure(code: ErrorCode) {
  return new ApiError(code, english[`error_${code}`]);
}
export function captureError(error: unknown): Error {
  return error instanceof Error ? error : failure('network');
}
export function describeError(error: unknown, translate: (key: ErrorKey) => string) {
  if (error instanceof ApiError && !error.rejected) {
    const key = `error_${error.code}`;
    if (Object.hasOwn(english, key)) return translate(key as ErrorKey);
  }
  if (error instanceof Error) return error.message;
  if (typeof error === 'string') return error;
  return translate('error_network');
}
export function validationStatus(invalid: boolean, message: string) {
  return invalid ? { type: 'error' as const, message } : undefined;
}

// Browser-owned cancellation is expected. A server canceled result can describe
// partial filesystem effects and must still reach the user.
export function isCancelled(error: unknown) {
  return error instanceof DOMException && error.name === 'AbortError';
}
