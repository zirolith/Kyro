export const LANGUAGES = ['c', 'cpp', 'python', 'java', 'rust', 'javascript'] as const;
export type LanguageId = (typeof LANGUAGES)[number];

export const JOB_STATUSES = [
  'queued',
  'mock_processing',
  'cancel_requested',
  'completed',
  'cancelled',
  'infrastructure_failed',
] as const;
export type JobStatus = (typeof JOB_STATUSES)[number];

export const TERMINAL_STATUSES = ['completed', 'cancelled', 'infrastructure_failed'] as const satisfies readonly JobStatus[];

export const JOB_PHASES = ['queue', 'mock_processing', 'cleanup'] as const;
export type JobPhase = (typeof JOB_PHASES)[number];

export const API_ERROR_CODES = [
  'invalid_request',
  'unauthorized',
  'origin_not_allowed',
  'csrf_invalid',
  'not_found',
  'idempotency_conflict',
  'payload_too_large',
  'unsupported_media_type',
  'session_concurrency_limit',
  'internal_error',
  'mock_capacity_exhausted',
  'service_unavailable',
] as const;
export type ApiErrorCode = (typeof API_ERROR_CODES)[number];

export const MAX_SOURCE_BYTES = 256 * 1024;
export const MAX_STDIN_BYTES = 64 * 1024;
export const MAX_IDEMPOTENCY_KEY_BYTES = 128;

export const SESSION_TIMEOUT_MS = 6_000;
export const SUBMIT_TIMEOUT_MS = 20_000;
export const GET_EXECUTION_TIMEOUT_MS = 5_000;
export const CANCEL_EXECUTION_TIMEOUT_MS = 10_000;

export function isTerminalStatus(status: JobStatus): boolean {
  return status === 'completed' || status === 'cancelled' || status === 'infrastructure_failed';
}

export interface SessionResponse {
  csrf_token: string;
  expires_at: string;
}

export interface FieldError {
  field: string;
  message: string;
}

export interface ApiErrorEnvelope {
  error: {
    code: ApiErrorCode;
    message: string;
    request_id: string;
    fields?: FieldError[];
  };
}

export interface JobMetadata {
  id: string;
  status: JobStatus;
  phase: JobPhase;
  language: LanguageId;
  mock_profile: string;
  execution_mode: 'mock';
  created_at: string;
  updated_at: string;
  started_at?: string;
  finished_at?: string;
  expires_at: string;
  cancel_requested_at?: string;
  status_url: string;
}

export interface SubmitExecutionRequest {
  language: LanguageId;
  source: string;
  stdin?: string;
}

export function mockProfileFor(language: LanguageId): string {
  return `kyro-mock-v1/${language}`;
}
