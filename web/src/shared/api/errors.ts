import type { ApiErrorCode, FieldError } from './contracts';
import { decodeApiErrorEnvelope } from './decoders';

export type ApiFailure =
  | { kind: 'network'; retryable: true }
  | { kind: 'timeout'; retryable: true }
  | { kind: 'aborted'; retryable: false }
  | {
      kind: 'http';
      status: number;
      code: ApiErrorCode;
      message: string;
      requestId: string;
      fields: FieldError[];
      retryable: boolean;
    }
  | { kind: 'contract'; reason: string; retryable: false };

export interface ApiSuccess<T> {
  ok: true;
  value: T;
  status: number;
  replayed: boolean;
}

export type ApiOutcome<T> = ApiSuccess<T> | { ok: false; error: ApiFailure };

export type HttpResult = { ok: true } | { ok: false; error: ApiFailure };

const RETRYABLE_HTTP_CODES = new Set<ApiErrorCode>([
  'session_concurrency_limit',
  'internal_error',
  'mock_capacity_exhausted',
  'service_unavailable',
]);

function isExpectedStatus(status: number, expected: readonly number[]): boolean {
  return expected.includes(status);
}

export function interpretHttpStatus(
  response: { status: number; body: unknown },
  expectedStatuses: readonly number[],
): HttpResult {
  if (isExpectedStatus(response.status, expectedStatuses)) return { ok: true };
  const decoded = decodeApiErrorEnvelope(response.body);
  if (!decoded.ok) {
    return { ok: false, error: { kind: 'contract', reason: 'invalid_error_envelope', retryable: false } };
  }
  const { code, message, request_id: requestId, fields } = decoded.value.error;
  return {
    ok: false,
    error: {
      kind: 'http',
      status: response.status,
      code,
      message,
      requestId,
      fields: fields ?? [],
      retryable: RETRYABLE_HTTP_CODES.has(code),
    },
  };
}

export function userMessageForFailure(failure: ApiFailure): string {
  switch (failure.kind) {
    case 'network':
      return 'The service could not be reached.';
    case 'timeout':
      return 'The request timed out.';
    case 'aborted':
      return 'The request was cancelled.';
    case 'contract':
      return 'The service returned an unexpected response.';
    case 'http':
      return failure.message;
  }
}
