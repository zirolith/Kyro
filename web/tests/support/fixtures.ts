import type { JobMetadata, SessionResponse } from '../../src/shared/api/contracts';

export const VALID_CSRF = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
export const VALID_SESSION: SessionResponse = {
  csrf_token: VALID_CSRF,
  expires_at: '2027-01-28T00:00:00Z',
};

export const JOB_ID = '00000000-0000-4000-8000-000000000001';

export function makeJob(overrides: Partial<JobMetadata> = {}): JobMetadata {
  const base: JobMetadata = {
    id: JOB_ID,
    status: 'queued',
    phase: 'queue',
    language: 'python',
    mock_profile: 'kyro-mock-v1/python',
    execution_mode: 'mock',
    created_at: '2026-12-29T00:00:00Z',
    updated_at: '2026-12-29T00:00:00Z',
    expires_at: '2027-01-28T00:00:00Z',
    status_url: `/v1/executions/${JOB_ID}`,
  };
  return { ...base, ...overrides };
}
