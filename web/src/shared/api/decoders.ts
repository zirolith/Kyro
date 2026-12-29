import {
  API_ERROR_CODES,
  JOB_PHASES,
  JOB_STATUSES,
  LANGUAGES,
  mockProfileFor,
  type ApiErrorCode,
  type ApiErrorEnvelope,
  type FieldError,
  type JobMetadata,
  type JobPhase,
  type JobStatus,
  type LanguageId,
  type SessionResponse,
} from './contracts';

export type DecodeResult<T> = { ok: true; value: T } | { ok: false; reason: string };

const CSRF_PATTERN = /^[A-Za-z0-9_-]{43}$/;
const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const TIMESTAMP_PATTERN = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?(?:Z|[+-]\d{2}:\d{2})$/;

function fail<T>(reason: string): DecodeResult<T> {
  return { ok: false, reason };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function hasExactKeys(value: Record<string, unknown>, required: readonly string[], optional: readonly string[] = []): boolean {
  const allowed = new Set([...required, ...optional]);
  const keys = Object.keys(value);
  if (required.some((key) => !(key in value))) return false;
  return keys.every((key) => allowed.has(key));
}

function isNonEmptyString(value: unknown): value is string {
  return typeof value === 'string' && value.length > 0;
}

function isTimestamp(value: unknown): value is string {
  return typeof value === 'string' && TIMESTAMP_PATTERN.test(value) && Number.isFinite(Date.parse(value));
}

function isOneOf<T extends string>(value: unknown, values: readonly T[]): value is T {
  return typeof value === 'string' && (values as readonly string[]).includes(value);
}

export function decodeSessionResponse(value: unknown): DecodeResult<SessionResponse> {
  if (!isRecord(value) || !hasExactKeys(value, ['csrf_token', 'expires_at'])) {
    return fail('invalid_session_response');
  }
  if (typeof value.csrf_token !== 'string' || !CSRF_PATTERN.test(value.csrf_token)) {
    return fail('invalid_session_csrf_token');
  }
  if (!isTimestamp(value.expires_at)) {
    return fail('invalid_session_expiry');
  }
  return { ok: true, value: { csrf_token: value.csrf_token, expires_at: value.expires_at } };
}

export function decodeJobMetadata(value: unknown): DecodeResult<JobMetadata> {
  if (
    !isRecord(value) ||
    !hasExactKeys(
      value,
      [
        'id',
        'status',
        'phase',
        'language',
        'mock_profile',
        'execution_mode',
        'created_at',
        'updated_at',
        'expires_at',
        'status_url',
      ],
      ['started_at', 'finished_at', 'cancel_requested_at'],
    )
  ) {
    return fail('invalid_job_metadata_shape');
  }
  if (typeof value.id !== 'string' || !UUID_PATTERN.test(value.id)) return fail('invalid_job_id');
  if (!isOneOf<JobStatus>(value.status, JOB_STATUSES)) return fail('invalid_job_status');
  if (!isOneOf<JobPhase>(value.phase, JOB_PHASES)) return fail('invalid_job_phase');
  if (!isOneOf<LanguageId>(value.language, LANGUAGES)) return fail('invalid_job_language');
  if (value.mock_profile !== mockProfileFor(value.language)) return fail('invalid_job_profile');
  if (value.execution_mode !== 'mock') return fail('invalid_execution_mode');
  if (!isTimestamp(value.created_at) || !isTimestamp(value.updated_at) || !isTimestamp(value.expires_at)) {
    return fail('invalid_job_timestamp');
  }
  if (value.status_url !== `/v1/executions/${value.id}`) return fail('invalid_status_url');

  const job: JobMetadata = {
    id: value.id,
    status: value.status,
    phase: value.phase,
    language: value.language,
    mock_profile: value.mock_profile,
    execution_mode: 'mock',
    created_at: value.created_at,
    updated_at: value.updated_at,
    expires_at: value.expires_at,
    status_url: value.status_url,
  };
  for (const key of ['started_at', 'finished_at', 'cancel_requested_at'] as const) {
    if (key in value) {
      const timestamp = value[key];
      if (!isTimestamp(timestamp)) return fail(`invalid_${key}`);
      job[key] = timestamp;
    }
  }
  return { ok: true, value: job };
}

function decodeFieldErrors(value: unknown): DecodeResult<FieldError[]> {
  if (!Array.isArray(value)) return fail('invalid_error_fields');
  const fields: FieldError[] = [];
  for (const item of value) {
    if (!isRecord(item) || !hasExactKeys(item, ['field', 'message'])) {
      return fail('invalid_error_field');
    }
    if (!isNonEmptyString(item.field) || !isNonEmptyString(item.message)) {
      return fail('invalid_error_field_value');
    }
    fields.push({ field: item.field, message: item.message });
  }
  return { ok: true, value: fields };
}

export function decodeApiErrorEnvelope(value: unknown): DecodeResult<ApiErrorEnvelope> {
  if (!isRecord(value) || !hasExactKeys(value, ['error']) || !isRecord(value.error)) {
    return fail('invalid_error_envelope');
  }
  const error = value.error;
  if (!hasExactKeys(error, ['code', 'message', 'request_id'], ['fields'])) {
    return fail('invalid_error_shape');
  }
  if (!isOneOf<ApiErrorCode>(error.code, API_ERROR_CODES)) return fail('invalid_error_code');
  if (!isNonEmptyString(error.message) || !isNonEmptyString(error.request_id)) {
    return fail('invalid_error_value');
  }
  const envelope: ApiErrorEnvelope = {
    error: {
      code: error.code,
      message: error.message,
      request_id: error.request_id,
    },
  };
  if ('fields' in error) {
    const fields = decodeFieldErrors(error.fields);
    if (!fields.ok) return fields;
    envelope.error.fields = fields.value;
  }
  return { ok: true, value: envelope };
}
