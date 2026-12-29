import { describe, expect, it } from 'vitest';
import { decodeApiErrorEnvelope, decodeJobMetadata, decodeSessionResponse } from '../../src/shared/api/decoders';
import { VALID_CSRF, VALID_SESSION, makeJob } from '../support/fixtures';

describe('API response decoders', () => {
  it('decodes the exact session response shape', () => {
    expect(decodeSessionResponse(VALID_SESSION)).toEqual({ ok: true, value: VALID_SESSION });
  });

  it.each([
    ['unknown field', { ...VALID_SESSION, extra: true }],
    ['missing expiry', { csrf_token: VALID_CSRF }],
    ['null token', { csrf_token: null, expires_at: VALID_SESSION.expires_at }],
    ['short token', { csrf_token: 'abc', expires_at: VALID_SESSION.expires_at }],
    ['bad expiry', { csrf_token: VALID_CSRF, expires_at: 'tomorrow' }],
  ])('rejects session response with %s', (_name, payload) => {
    expect(decodeSessionResponse(payload).ok).toBe(false);
  });

  it('decodes complete job metadata including optional timestamps', () => {
    const job = makeJob({
      status: 'cancel_requested',
      phase: 'mock_processing',
      started_at: '2026-12-29T00:00:01Z',
      cancel_requested_at: '2026-12-29T00:00:02Z',
    });
    expect(decodeJobMetadata(job)).toEqual({ ok: true, value: job });
  });

  it('decodes terminal job metadata without optional timestamp fields', () => {
    const job = makeJob({ status: 'completed', phase: 'cleanup', finished_at: '2026-12-29T00:00:03Z' });
    expect(decodeJobMetadata(job)).toEqual({ ok: true, value: job });
  });

  it.each([
    ['extra field', { ...makeJob(), stdout: 'secret' }],
    ['null optional timestamp', { ...makeJob(), started_at: null }],
    ['invalid optional timestamp', { ...makeJob(), finished_at: 'not-a-date' }],
    ['bad status', { ...makeJob(), status: 'running' }],
    ['bad phase', { ...makeJob(), phase: 'compile' }],
    ['bad language', { ...makeJob(), language: 'go' }],
    ['mismatched profile', { ...makeJob(), mock_profile: 'kyro-mock-v1/rust' }],
    ['non-mock mode', { ...makeJob(), execution_mode: 'real' }],
    ['wrong status URL', { ...makeJob(), status_url: '/elsewhere' }],
    ['non-canonical ID', { ...makeJob(), id: 'ABCDEFAB-0000-4000-8000-00000000000A', status_url: '/v1/executions/ABCDEFAB-0000-4000-8000-00000000000A' }],
    ['missing required timestamp', { ...makeJob(), expires_at: undefined }],
  ])('rejects job metadata with %s', (_name, payload) => {
    expect(decodeJobMetadata(payload).ok).toBe(false);
  });

  it('decodes the exact error envelope with optional fields', () => {
    const envelope = {
      error: {
        code: 'invalid_request',
        message: 'The request is invalid.',
        request_id: 'request-1',
        fields: [{ field: 'source', message: 'exceeds the allowed size' }],
      },
    };
    expect(decodeApiErrorEnvelope(envelope)).toEqual({ ok: true, value: envelope });
  });

  it.each([
    ['unknown code', { error: { code: 'quota_exceeded', message: 'm', request_id: 'r' } }],
    ['extra top-level key', { error: { code: 'not_found', message: 'm', request_id: 'r' }, extra: true }],
    ['empty message', { error: { code: 'not_found', message: '', request_id: 'r' } }],
    ['invalid fields', { error: { code: 'invalid_request', message: 'm', request_id: 'r', fields: [{ field: 'x' }] } }],
    ['null fields', { error: { code: 'invalid_request', message: 'm', request_id: 'r', fields: null } }],
  ])('rejects error envelope with %s', (_name, payload) => {
    expect(decodeApiErrorEnvelope(payload).ok).toBe(false);
  });
});
