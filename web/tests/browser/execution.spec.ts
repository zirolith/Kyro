import { expect, test } from '@playwright/test';
import type { BrowserContext, Route } from '@playwright/test';
import { installSessionApi, openHarness, CSRF_COOKIE, SESSION_COOKIE, TEST_ORIGIN } from './apiFixture';

const JOB_ID = '00000000-0000-4000-8000-0000000000a1';

function errorBody(code: string, message: string) {
  return { error: { code, message, request_id: 'fixture-request' } };
}

function job(status = 'queued') {
  return {
    id: JOB_ID,
    status,
    phase: status === 'queued' ? 'queue' : 'mock_processing',
    language: 'python',
    mock_profile: 'kyro-mock-v1/python',
    execution_mode: 'mock',
    created_at: '2026-12-29T00:00:00Z',
    updated_at: '2026-12-29T00:00:01Z',
    expires_at: '2027-01-28T00:00:00Z',
    status_url: `/v1/executions/${JOB_ID}`,
  };
}

async function fulfillJson(route: Route, status: number, body: unknown, headers: Record<string, string> = {}) {
  await route.fulfill({
    status,
    contentType: 'application/json; charset=utf-8',
    headers: { 'Cache-Control': 'no-store', ...headers },
    body: JSON.stringify(body),
  });
}

async function jarCookie(context: BrowserContext, name: string): Promise<string | undefined> {
  const cookies = await context.cookies('http://127.0.0.1:4173');
  return cookies.find((cookie) => cookie.name === name)?.value;
}

interface SubmissionFixtureOptions {
  getStatus?: number | (() => Promise<void>);
  deleteMode?: 'abort' | 'normal';
}

interface ExecutionCalls {
  posts: number;
  gets: number;
  deletes: number;
  lastBody?: string;
}

async function installExecutionApi(
  context: BrowserContext,
  sessionApi: Awaited<ReturnType<typeof installSessionApi>>,
  options: SubmissionFixtureOptions = {},
): Promise<ExecutionCalls> {
  const calls: ExecutionCalls = { posts: 0, gets: 0, deletes: 0 };
  const byKey = new Map<string, string>();
  let currentJob = job();

  await context.route('**/v1/executions**', async (route) => {
    const req = route.request();
    const url = new URL(req.url());
    const sessionToken = await jarCookie(context, SESSION_COOKIE);
    const csrfCookie = await jarCookie(context, CSRF_COOKIE);
    if (!sessionToken) {
      await fulfillJson(route, 401, errorBody('unauthorized', 'An active anonymous session is required.'));
      return;
    }
    const sessionCsrf = sessionApi.csrfForToken(sessionToken);
    if (!sessionCsrf || sessionCsrf !== csrfCookie) {
      await fulfillJson(route, 401, errorBody('unauthorized', 'An active anonymous session is required.'));
      return;
    }
    if (url.pathname === '/v1/executions' && req.method() === 'POST') {
      calls.posts += 1;
      if (req.headers()['origin'] !== 'http://127.0.0.1:4173') {
        await fulfillJson(route, 403, errorBody('origin_not_allowed', 'The request origin is not allowed.'));
        return;
      }
      if (req.headers()['x-kyro-csrf'] !== sessionCsrf) {
        await fulfillJson(route, 403, errorBody('csrf_invalid', 'The request could not be verified.'));
        return;
      }
      if (req.headers()['content-type'] !== 'application/json') {
        await fulfillJson(route, 415, errorBody('unsupported_media_type', 'Content-Type must be application/json.'));
        return;
      }
      const key = req.headers()['idempotency-key'];
      const body = req.postData() ?? '';
      calls.lastBody = body;
      if (!key) {
        await fulfillJson(route, 400, errorBody('invalid_request', 'The request is invalid.'));
        return;
      }
      const parsed = JSON.parse(body) as { language: string; source: string; stdin?: string };
      if (byKey.has(key)) {
        await fulfillJson(route, 200, currentJob, { 'Idempotency-Replayed': 'true' });
      } else {
        if (parsed.language === 'python' && parsed.source.length > 0) {
          byKey.set(key, body);
        }
        currentJob = job();
        await fulfillJson(route, 202, currentJob);
      }
      return;
    }
    if (url.pathname === `/v1/executions/${JOB_ID}` && req.method() === 'GET') {
      calls.gets += 1;
      if (typeof options.getStatus === 'number') {
        if (options.getStatus === 401) {
          await fulfillJson(route, 401, errorBody('unauthorized', 'An active anonymous session is required.'));
          return;
        }
        await fulfillJson(route, options.getStatus, errorBody('internal_error', 'The request could not be completed.'));
        return;
      }
      if (options.getStatus) await options.getStatus();
      await fulfillJson(route, 200, currentJob);
      return;
    }
    if (url.pathname === `/v1/executions/${JOB_ID}` && req.method() === 'DELETE') {
      calls.deletes += 1;
      if (req.headers()['origin'] !== 'http://127.0.0.1:4173') {
        await fulfillJson(route, 403, errorBody('origin_not_allowed', 'The request origin is not allowed.'));
        return;
      }
      if (req.headers()['x-kyro-csrf'] !== sessionCsrf) {
        await fulfillJson(route, 403, errorBody('csrf_invalid', 'The request could not be verified.'));
        return;
      }
      if (options.deleteMode === 'abort') {
        await route.abort('failed');
        return;
      }
      currentJob = job('cancel_requested');
      await fulfillJson(route, 202, currentJob);
      return;
    }
    await fulfillJson(route, 404, errorBody('not_found', 'The requested resource was not found.'));
  });
  return calls;
}

test.describe('browser API integration and privacy', () => {
  test('submits the exact snapshot and replays same-key payloads against the same-origin fixture', async ({
    context,
  }) => {
    const sessionApi = await installSessionApi(context);
    const execCalls = await installExecutionApi(context, sessionApi);
    const page = await openHarness(context);
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const client = await page.evaluate((sid) => window.__kyroTest.executionCreate(sid), session);
    const first = await page.evaluate(
      (cid) =>
        window.__kyroTest.executionSubmit(cid, {
          language: 'python',
          source: 'print("first")',
          stdin: 'hello\n',
          key: 'browser-key-1',
        }),
      client,
    );
    expect(first).toMatchObject({ kind: 'accepted', job: { execution_mode: 'mock', status: 'queued' } });
    const second = await page.evaluate(
      (cid) =>
        window.__kyroTest.executionSubmit(cid, {
          language: 'python',
          source: 'print("first")',
          stdin: 'hello\n',
          key: 'browser-key-1',
        }),
      client,
    );
    expect(second).toMatchObject({ kind: 'replayed', job: { id: JOB_ID } });
    expect(execCalls.posts).toBe(2);
    expect(execCalls.lastBody).toBe('{"language":"python","source":"print(\\"first\\")","stdin":"hello\\n"}');
    expect(sessionApi.calls.sessionsCreated).toBe(1);
  });

  test('real same-origin HTTP server receives HttpOnly session and CSRF cookies', async ({ context }) => {
    const page = await openHarness(context);
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const ensured = (await page.evaluate((sid) => window.__kyroTest.sessionEnsure(sid), session)) as {
      ok: boolean;
      csrfToken?: string;
    };
    expect(ensured.ok).toBe(true);
    const csrfToken = ensured.csrfToken;
    if (!csrfToken) throw new Error('expected CSRF token');

    const cookies = await context.cookies(TEST_ORIGIN);
    const sessionCookie = cookies.find((cookie) => cookie.name === SESSION_COOKIE);
    const csrfCookie = cookies.find((cookie) => cookie.name === CSRF_COOKIE);
    expect(sessionCookie).toMatchObject({ httpOnly: true, sameSite: 'Strict', path: '/' });
    expect(sessionCookie?.value).toBeTruthy();
    expect(csrfCookie).toMatchObject({
      httpOnly: true,
      sameSite: 'Strict',
      path: '/',
      value: csrfToken,
    });
    expect(await page.evaluate(() => document.cookie)).toBe('');

    const client = await page.evaluate((sid) => window.__kyroTest.executionCreate(sid), session);
    const submitted = (await page.evaluate(
      (cid) =>
        window.__kyroTest.executionSubmit(cid, {
          language: 'python',
          source: 'print("server cookie")',
          stdin: 'hello\n',
          key: 'server-cookie-key',
        }),
      client,
    )) as { kind: string; job: { id: string } };
    expect(submitted.kind).toBe('accepted');
    expect(submitted.job.id).toBeTruthy();

    const fetched = await page.evaluate(
      ({ cid, jobId }) => window.__kyroTest.executionGet(cid, jobId),
      { cid: client, jobId: submitted.job.id },
    );
    expect(fetched).toMatchObject({ kind: 'success', job: { id: submitted.job.id } });

    const audit = (await page.evaluate(async (csrf) => {
      const response = await fetch(`/__kyro_test/cookie-audit?csrf=${encodeURIComponent(csrf)}`);
      return response.json();
    }, csrfToken)) as {
      entries: Array<{
        method: string;
        path: string;
        status: number;
        cookieHeader: string;
        cookies: Record<string, string>;
      }>;
    };

    const executionPost = audit.entries.find(
      (entry) => entry.method === 'POST' && entry.path === '/v1/executions',
    );
    expect(executionPost).toBeDefined();
    expect(executionPost?.status).toBe(202);
    expect(executionPost?.cookies[SESSION_COOKIE]).toBe(sessionCookie?.value);
    expect(executionPost?.cookies[CSRF_COOKIE]).toBe(csrfToken);
    expect(executionPost?.cookieHeader).toContain(`${SESSION_COOKIE}=`);
    expect(executionPost?.cookieHeader).toContain(`${CSRF_COOKIE}=`);

    const executionGet = audit.entries.find(
      (entry) => entry.method === 'GET' && entry.path === `/v1/executions/${submitted.job.id}`,
    );
    expect(executionGet).toBeDefined();
    expect(executionGet?.status).toBe(200);
    expect(executionGet?.cookies[SESSION_COOKIE]).toBe(sessionCookie?.value);
    expect(executionGet?.cookies[CSRF_COOKIE]).toBe(csrfToken);
    expect(executionGet?.cookieHeader).toContain(`${SESSION_COOKIE}=`);
    expect(executionGet?.cookieHeader).toContain(`${CSRF_COOKIE}=`);
  });

  test('poller stops on GET 401 without bootstrapping a new session or retrying the old job', async ({ context }) => {
    const sessionApi = await installSessionApi(context);
    const execCalls = await installExecutionApi(context, sessionApi, { getStatus: 401 });
    const page = await openHarness(context);
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const ensured = await page.evaluate((sid) => window.__kyroTest.sessionEnsure(sid), session);
    expect(ensured).toMatchObject({ ok: true });
    expect(sessionApi.calls.requests).toBe(1);
    const client = await page.evaluate((sid) => window.__kyroTest.executionCreate(sid), session);
    const poller = await page.evaluate(
      ({ cid }) =>
        window.__kyroTest.pollerCreate(cid, {
          initialDelayMs: 10,
          delayFactor: 1.5,
          maxDelayMs: 100,
          jitter: 0,
          transientInitialDelayMs: 20,
          transientFactor: 2,
          transientMaxDelayMs: 100,
          requestTimeoutMs: 1000,
          maxWindowMs: 5000,
        }),
      { cid: client },
    );
    await page.evaluate(({ pid, initialJob }) => window.__kyroTest.pollerStart(pid, initialJob), {
      pid: poller,
      initialJob: job(),
    });
    await expect
      .poll(() => page.evaluate((pid) => window.__kyroTest.pollerState(pid), poller))
      .toMatchObject({ status: 'stopped', stopReason: 'session_expired' });
    expect(execCalls.gets).toBe(1);
    expect(sessionApi.calls.requests).toBe(1);
    expect(await page.evaluate((sid) => window.__kyroTest.sessionCurrent(sid), session)).toBeNull();
    await page.waitForTimeout(100);
    expect(execCalls.gets).toBe(1);
  });

  test('ambiguous DELETE is not retried automatically and explicit GET reconciles confirmed server state', async ({
    context,
  }) => {
    const sessionApi = await installSessionApi(context);
    const execCalls = await installExecutionApi(context, sessionApi, { deleteMode: 'abort' });
    const page = await openHarness(context);
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    await page.evaluate((sid) => window.__kyroTest.sessionEnsure(sid), session);
    const client = await page.evaluate((sid) => window.__kyroTest.executionCreate(sid), session);
    const ambiguous = await page.evaluate(({ cid, id }) => window.__kyroTest.executionCancel(cid, id), {
      cid: client,
      id: JOB_ID,
    });
    expect(ambiguous).toEqual({ kind: 'ambiguous', cause: 'network' });
    expect(execCalls.deletes).toBe(1);
    const reconciled = await page.evaluate(({ cid, id }) => window.__kyroTest.executionGet(cid, id), {
      cid: client,
      id: JOB_ID,
    });
    expect(reconciled).toMatchObject({ kind: 'success', job: { status: 'queued' } });
    expect(execCalls.gets).toBe(1);
    expect(execCalls.deletes).toBe(1);
  });

  test('browser storage audit keeps secrets out of storage and only persists approved source drafts', async ({
    context,
  }) => {
    const sessionApi = await installSessionApi(context);
    const execCalls = await installExecutionApi(context, sessionApi);
    const page = await openHarness(context);
    const draftStore = await page.evaluate(() => window.__kyroTest.draftCreate({ dbName: 'kyro-drafts-audit' }));
    await page.evaluate(
      ({ id }) => window.__kyroTest.draftSave(id, 'python', 'print("draft source")', 0),
      { id: draftStore },
    );
    const session = await page.evaluate(() => window.__kyroTest.sessionCreate({ lockMode: 'web-locks' }));
    const ensured = (await page.evaluate((sid) => window.__kyroTest.sessionEnsure(sid), session)) as {
      csrfToken: string;
    };
    const client = await page.evaluate((sid) => window.__kyroTest.executionCreate(sid), session);
    await page.evaluate(
      (cid) =>
        window.__kyroTest.executionSubmit(cid, {
          language: 'python',
          source: 'print("submitted source only")',
          stdin: 'secret-stdin-only',
          key: 'secret-idempotency-key',
        }),
      client,
    );
    expect(execCalls.posts).toBe(1);
    const cookies = await context.cookies();
    const rawSessionCookie = cookies.find((cookie) => cookie.name === SESSION_COOKIE)?.value;
    expect(rawSessionCookie).toBeTruthy();

    const snapshot = await page.evaluate(() => window.__kyroTest.storageSnapshot());
    expect(snapshot.localStorage).toEqual({});
    expect(snapshot.sessionStorage).toEqual({});
    expect(snapshot.documentCookie).toBe('');
    const serialized = JSON.stringify(snapshot);
    expect(serialized).not.toContain(ensured.csrfToken);
    expect(serialized).not.toContain(rawSessionCookie ?? '__missing__');
    expect(serialized).not.toContain('secret-idempotency-key');
    expect(serialized).not.toContain('secret-stdin-only');
    expect(serialized).not.toContain('submitted source only');
    const draftDb = snapshot.databases.find((db) => db.name === 'kyro-drafts-audit');
    expect(draftDb?.stores.drafts).toEqual([
      expect.objectContaining({ language: 'python', source: 'print("draft source")' }),
    ]);
  });
});
