import { describe, expect, it, vi } from 'vitest';
import { createExecutionClient } from '../../src/shared/api/executionClient';
import type { Transport, TransportRequest, TransportResult } from '../../src/shared/api/transport';
import type { SessionCoordinator, SessionReady, SessionResult } from '../../src/features/session/types';
import { createSubmissionSnapshot, serializeSubmission } from '../../src/features/execution/submission';
import { JOB_ID, VALID_CSRF, VALID_SESSION, makeJob } from '../support/fixtures';

function transportResponse(
  status: number,
  body: unknown,
  headers: Record<string, string> = {},
): TransportResult {
  return {
    ok: true,
    response: { status, body, headers: new Headers(headers) },
  };
}

class QueueTransport implements Transport {
  readonly requests: TransportRequest[] = [];
  private readonly results: TransportResult[] = [];

  enqueue(...results: TransportResult[]): this {
    this.results.push(...results);
    return this;
  }

  async send(request: TransportRequest): Promise<TransportResult> {
    this.requests.push(request);
    const result = this.results.shift();
    if (!result) throw new Error('no scripted transport result');
    return result;
  }
}

function fakeSession(initial: SessionReady | null = null): SessionCoordinator & {
  ensure: ReturnType<typeof vi.fn>;
  recoverAfterCsrfFailure: ReturnType<typeof vi.fn>;
  invalidate: ReturnType<typeof vi.fn>;
  setCurrent(next: SessionReady | null): void;
} {
  let current = initial;
  const ensure = vi.fn(async (): Promise<SessionResult> => {
    current ??= {
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    };
    return current;
  });
  const recoverAfterCsrfFailure = vi.fn(
    async (expected: { csrfToken: string; expiresAt: string }): Promise<SessionResult> => {
      if (current && current.csrfToken === expected.csrfToken && current.expiresAt === expected.expiresAt) {
        return current;
      }
      current = null;
      return { ok: false, kind: 'session_changed', retryable: false };
    },
  );
  const invalidate = vi.fn(() => {
    current = null;
  });
  return {
    ensure,
    recoverAfterCsrfFailure,
    invalidate,
    current: () => current,
    setCurrent(next) {
      current = next;
    },
  };
}

function makeSnapshot(key = 'idem-key-1') {
  return createSubmissionSnapshot(
    { language: 'python', source: 'print(1)\n', stdin: 'hello\n' },
    { keyGenerator: () => key },
  );
}

describe('ExecutionClient', () => {
  it('submits with exact headers, payload and idempotency key, then returns accepted metadata', async () => {
    const snapshot = makeSnapshot();
    const job = makeJob();
    const transport = new QueueTransport().enqueue(transportResponse(202, job));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'accepted', job });
    expect(transport.requests).toHaveLength(1);
    const request = transport.requests[0];
    expect(request).toMatchObject({
      method: 'POST',
      path: '/v1/executions',
      headers: {
        'Content-Type': 'application/json',
        'X-Kyro-CSRF': VALID_CSRF,
        'Idempotency-Key': 'idem-key-1',
      },
      body: serializeSubmission(snapshot),
    });
    expect(request?.headers).not.toHaveProperty('Origin');
  });

  it('recognizes an idempotent replay only with the exact 200 + header contract', async () => {
    const snapshot = makeSnapshot();
    const job = makeJob({ status: 'completed', phase: 'cleanup' });
    const transport = new QueueTransport()
      .enqueue(transportResponse(200, job, { 'Idempotency-Replayed': 'true' }))
      .enqueue(transportResponse(200, job));
    const client = createExecutionClient(transport, fakeSession());

    expect(await client.submit(snapshot)).toEqual({ kind: 'replayed', job });
    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'unverifiable' });
  });

  it('returns explicit ambiguous outcomes for post-dispatch network failure without retry or new key', async () => {
    const snapshot = makeSnapshot();
    const transport = new QueueTransport().enqueue({
      ok: false,
      error: { kind: 'network', retryable: true },
    });
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'network' });
    expect(transport.requests).toHaveLength(1);
    expect(transport.requests[0]?.headers?.['Idempotency-Key']).toBe('idem-key-1');
    expect(transport.requests[0]?.body).toBe(serializeSubmission(snapshot));
    expect(session.ensure).toHaveBeenCalledTimes(1);
  });

  it('recovers from csrf_invalid at most once using the same key and exact payload', async () => {
    const snapshot = makeSnapshot();
    const error = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-1',
      },
    };
    const job = makeJob();
    const transport = new QueueTransport()
      .enqueue(transportResponse(403, error))
      .enqueue(transportResponse(202, job));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'accepted', job });
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(2);
    expect(transport.requests[0]?.headers?.['Idempotency-Key']).toBe('idem-key-1');
    expect(transport.requests[1]?.headers?.['Idempotency-Key']).toBe('idem-key-1');
    expect(transport.requests[0]?.body).toBe(transport.requests[1]?.body);
  });

  it('never retries a submission after a second csrf_invalid', async () => {
    const snapshot = makeSnapshot();
    const error = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-1',
      },
    };
    const transport = new QueueTransport()
      .enqueue(transportResponse(403, error))
      .enqueue(transportResponse(403, error));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    const outcome = await client.submit(snapshot);
    expect(outcome.kind).toBe('rejected');
    expect(transport.requests).toHaveLength(2);
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
  });

  it('does not retry if CSRF recovery returns a different session', async () => {
    const snapshot = makeSnapshot();
    const error = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-1',
      },
    };
    const transport = new QueueTransport().enqueue(transportResponse(403, error));
    const session = fakeSession();
    session.recoverAfterCsrfFailure.mockResolvedValueOnce({
      ok: false,
      kind: 'session_changed',
      retryable: false,
    });
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(transport.requests).toHaveLength(1);
  });

  it('never bootstraps a new session or retries a submission on 401', async () => {
    const snapshot = makeSnapshot();
    const unauthorized = {
      error: {
        code: 'unauthorized',
        message: 'An active anonymous session is required.',
        request_id: 'r-1',
      },
    };
    const transport = new QueueTransport().enqueue(transportResponse(401, unauthorized));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'session_expired' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(session.recoverAfterCsrfFailure).not.toHaveBeenCalled();
    expect(session.invalidate).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('maps 409 conflict and capacity errors as rejected without automatic retry', async () => {
    const snapshot = makeSnapshot();
    const conflict = {
      error: {
        code: 'idempotency_conflict',
        message: 'The idempotency key was already used for a different request.',
        request_id: 'r-1',
      },
    };
    const capacity = {
      error: {
        code: 'mock_capacity_exhausted',
        message: 'Mock execution capacity is temporarily exhausted.',
        request_id: 'r-2',
      },
    };
    const transport = new QueueTransport()
      .enqueue(transportResponse(409, conflict))
      .enqueue(transportResponse(503, capacity));
    const client = createExecutionClient(transport, fakeSession());
    const rejected = await client.submit(snapshot);
    expect(rejected.kind).toBe('rejected');
    const rejectedCapacity = await client.submit(snapshot);
    expect(rejectedCapacity.kind).toBe('rejected');
    expect(transport.requests).toHaveLength(2);
  });

  it('treats malformed 202 metadata as ambiguous, not accepted', async () => {
    const snapshot = makeSnapshot();
    const transport = new QueueTransport().enqueue(transportResponse(202, { ...makeJob(), extra: true }));
    const client = createExecutionClient(transport, fakeSession());
    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'unverifiable' });
  });

  it('GET 401 terminates without bootstrap or retry and invalidates cached session', async () => {
    const session = fakeSession({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    });
    const transport = new QueueTransport().enqueue(
      transportResponse(401, {
        error: { code: 'unauthorized', message: 'An active anonymous session is required.', request_id: 'r' },
      }),
    );
    const client = createExecutionClient(transport, session);
    const outcome = await client.getExecution(JOB_ID);
    expect(outcome.kind).toBe('failure');
    expect(session.invalidate).toHaveBeenCalledTimes(1);
    expect(session.ensure).not.toHaveBeenCalled();
    expect(session.recoverAfterCsrfFailure).not.toHaveBeenCalled();
    expect(transport.requests).toHaveLength(1);
    expect(transport.requests[0]).toMatchObject({ method: 'GET', path: `/v1/executions/${JOB_ID}` });
    expect(transport.requests[0]?.headers).toBeUndefined();
  });

  it('DELETE cancellation requires an existing session and never bootstraps one', async () => {
    const session = fakeSession();
    const transport = new QueueTransport();
    const client = createExecutionClient(transport, session);
    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'session_expired' });
    expect(session.ensure).not.toHaveBeenCalled();
    expect(transport.requests).toHaveLength(0);
  });

  it('DELETE ambiguous outcome does not auto-issue another DELETE; confirmed metadata is required', async () => {
    const session = fakeSession({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    });
    const job = makeJob({ status: 'cancel_requested', phase: 'mock_processing' });
    const transport = new QueueTransport()
      .enqueue({ ok: false, error: { kind: 'timeout', retryable: true } })
      .enqueue(transportResponse(202, job))
      .enqueue(transportResponse(202, { ...job, extra: true }));
    const client = createExecutionClient(transport, session);

    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'ambiguous', cause: 'timeout' });
    expect(transport.requests).toHaveLength(1);
    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'confirmed', job });
    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'ambiguous', cause: 'unverifiable' });
  });

  it('DELETE 403 uses single same-session recovery; 401 never recovers', async () => {
    const csrf = {
      error: { code: 'csrf_invalid', message: 'The request could not be verified.', request_id: 'r' },
    };
    const unauthorized = {
      error: { code: 'unauthorized', message: 'An active anonymous session is required.', request_id: 'r' },
    };
    const job = makeJob({ status: 'cancel_requested', phase: 'mock_processing' });
    const session = fakeSession({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    });
    const transport = new QueueTransport()
      .enqueue(transportResponse(403, csrf))
      .enqueue(transportResponse(202, job))
      .enqueue(transportResponse(401, unauthorized));
    const client = createExecutionClient(transport, session);

    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'confirmed', job });
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(await client.cancelExecution(JOB_ID)).toEqual({ kind: 'session_expired' });
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(session.ensure).not.toHaveBeenCalled();
  });

  it('keeps DELETE cancellation HTTP 500 and 503 service errors rejected without retry', async () => {
    const session = fakeSession({
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    });
    const transport = new QueueTransport()
      .enqueue(
        transportResponse(500, {
          error: {
            code: 'internal_error',
            message: 'The request could not be completed.',
            request_id: 'r-500',
          },
        }),
      )
      .enqueue(
        transportResponse(503, {
          error: {
            code: 'service_unavailable',
            message: 'The service is shutting down.',
            request_id: 'r-503',
          },
        }),
      );
    const client = createExecutionClient(transport, session);

    expect(await client.cancelExecution(JOB_ID)).toMatchObject({
      kind: 'rejected',
      error: { kind: 'http', status: 500, code: 'internal_error' },
    });
    expect(await client.cancelExecution(JOB_ID)).toMatchObject({
      kind: 'rejected',
      error: { kind: 'http', status: 503, code: 'service_unavailable' },
    });
    expect(transport.requests).toHaveLength(2);
    expect(session.ensure).not.toHaveBeenCalled();
    expect(session.recoverAfterCsrfFailure).not.toHaveBeenCalled();
  });

  it('keeps an ambiguous submission bound to its session and reuses the exact key and payload on retry', async () => {
    const snapshot = makeSnapshot('idem-same-session');
    const job = makeJob();
    const transport = new QueueTransport()
      .enqueue({ ok: false, error: { kind: 'network', retryable: true } })
      .enqueue(transportResponse(202, job));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'network' });
    expect(await client.submit(snapshot)).toEqual({ kind: 'accepted', job });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(2);
    expect(transport.requests[1]).toMatchObject({
      method: 'POST',
      path: '/v1/executions',
      headers: {
        'Content-Type': 'application/json',
        'X-Kyro-CSRF': VALID_CSRF,
        'Idempotency-Key': 'idem-same-session',
      },
      body: serializeSubmission(snapshot),
    });
    expect(transport.requests[1]?.headers).toEqual(transport.requests[0]?.headers);
    expect(transport.requests[1]?.body).toBe(transport.requests[0]?.body);
  });

  it('returns session_changed without bootstrapping or dispatching when an explicit retry follows session expiry', async () => {
    const snapshot = makeSnapshot('idem-expired');
    const transport = new QueueTransport().enqueue({
      ok: false,
      error: { kind: 'timeout', retryable: true },
    });
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'timeout' });
    session.setCurrent(null);
    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('returns session_changed without bootstrapping or dispatching when an explicit retry follows session invalidation', async () => {
    const snapshot = makeSnapshot('idem-invalidated');
    const transport = new QueueTransport().enqueue({
      ok: false,
      error: { kind: 'network', retryable: true },
    });
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'network' });
    session.invalidate();
    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('returns session_changed without bootstrapping or dispatching when an explicit retry follows session replacement', async () => {
    const snapshot = makeSnapshot('idem-replaced');
    const transport = new QueueTransport().enqueue({
      ok: false,
      error: { kind: 'network', retryable: true },
    });
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'network' });
    session.setCurrent({
      ok: true,
      csrfToken: 'BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB',
      expiresAt: '2027-02-28T00:00:00Z',
    });
    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('classifies HTTP 500 internal_error after dispatch as ambiguous and allows same-session explicit replay', async () => {
    const snapshot = makeSnapshot('idem-500');
    const job = makeJob();
    const transport = new QueueTransport()
      .enqueue(
        transportResponse(500, {
          error: {
            code: 'internal_error',
            message: 'The request could not be completed.',
            request_id: 'r-500',
          },
        }),
      )
      .enqueue(transportResponse(202, job));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'unverifiable' });
    expect(transport.requests).toHaveLength(1);
    expect(await client.submit(snapshot)).toEqual({ kind: 'accepted', job });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(2);
    expect(transport.requests[1]?.headers?.['Idempotency-Key']).toBe('idem-500');
    expect(transport.requests[1]?.body).toBe(transport.requests[0]?.body);
  });

  it('classifies HTTP 503 service_unavailable after dispatch as ambiguous without automatic retry', async () => {
    const snapshot = makeSnapshot('idem-503');
    const transport = new QueueTransport().enqueue(
      transportResponse(503, {
        error: {
          code: 'service_unavailable',
          message: 'The service is shutting down.',
          request_id: 'r-503',
        },
      }),
    );
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'ambiguous', cause: 'unverifiable' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('keeps definite pre-admission submission errors rejected without retry', async () => {
    const cases = [
      { status: 400, code: 'invalid_request', message: 'The request is invalid.' },
      { status: 403, code: 'origin_not_allowed', message: 'The request origin is not allowed.' },
      { status: 409, code: 'idempotency_conflict', message: 'The idempotency key was already used.' },
      { status: 413, code: 'payload_too_large', message: 'The request is too large.' },
      { status: 415, code: 'unsupported_media_type', message: 'Content-Type must be application/json.' },
      { status: 429, code: 'session_concurrency_limit', message: 'Too many active jobs for this session.' },
      { status: 503, code: 'mock_capacity_exhausted', message: 'Mock execution capacity is exhausted.' },
    ] as const;
    const snapshot = makeSnapshot('idem-rejected');
    const transport = new QueueTransport();
    for (const item of cases) {
      transport.enqueue(
        transportResponse(item.status, {
          error: { code: item.code, message: item.message, request_id: 'r-rejected' },
        }),
      );
    }
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    for (const item of cases) {
      const outcome = await client.submit(snapshot);
      expect(outcome).toMatchObject({
        kind: 'rejected',
        error: { kind: 'http', status: item.status, code: item.code },
      });
    }
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(cases.length);
  });

  it('performs one same-session CSRF recovery retry with the bound fingerprint and exact payload', async () => {
    const snapshot = makeSnapshot('idem-csrf-bound');
    const job = makeJob();
    const csrf = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-csrf',
      },
    };
    const transport = new QueueTransport()
      .enqueue(transportResponse(403, csrf))
      .enqueue(transportResponse(202, job));
    const session = fakeSession();
    const client = createExecutionClient(transport, session);

    expect(await client.submit(snapshot)).toEqual({ kind: 'accepted', job });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledWith(
      { csrfToken: VALID_CSRF, expiresAt: VALID_SESSION.expires_at },
      undefined,
    );
    expect(transport.requests).toHaveLength(2);
    expect(transport.requests[0]?.headers?.['Idempotency-Key']).toBe('idem-csrf-bound');
    expect(transport.requests[1]?.headers?.['Idempotency-Key']).toBe('idem-csrf-bound');
    expect(transport.requests[1]?.body).toBe(transport.requests[0]?.body);
  });

  it('returns session_changed without retrying when the session is invalidated after CSRF recovery succeeds', async () => {
    const snapshot = makeSnapshot('idem-csrf-invalidated');
    const csrf = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-csrf',
      },
    };
    const transport = new QueueTransport().enqueue(transportResponse(403, csrf));
    const ready: SessionReady = {
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    };
    const session = fakeSession(ready);
    const client = createExecutionClient(transport, session);
    session.recoverAfterCsrfFailure.mockImplementationOnce(() => {
      const result = Promise.resolve<SessionResult>(ready);
      queueMicrotask(() => session.invalidate());
      return result;
    });

    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });

  it('returns session_changed without retrying when a different session replaces the session after CSRF recovery succeeds', async () => {
    const snapshot = makeSnapshot('idem-csrf-replaced');
    const csrf = {
      error: {
        code: 'csrf_invalid',
        message: 'The request could not be verified.',
        request_id: 'r-csrf',
      },
    };
    const transport = new QueueTransport().enqueue(transportResponse(403, csrf));
    const ready: SessionReady = {
      ok: true,
      csrfToken: VALID_CSRF,
      expiresAt: VALID_SESSION.expires_at,
    };
    const session = fakeSession(ready);
    const client = createExecutionClient(transport, session);
    session.recoverAfterCsrfFailure.mockImplementationOnce(() => {
      const result = Promise.resolve<SessionResult>(ready);
      queueMicrotask(() =>
        session.setCurrent({
          ok: true,
          csrfToken: 'CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC',
          expiresAt: '2027-03-28T00:00:00Z',
        }),
      );
      return result;
    });

    expect(await client.submit(snapshot)).toEqual({ kind: 'session_changed' });
    expect(session.ensure).toHaveBeenCalledTimes(1);
    expect(session.recoverAfterCsrfFailure).toHaveBeenCalledTimes(1);
    expect(transport.requests).toHaveLength(1);
  });
});
