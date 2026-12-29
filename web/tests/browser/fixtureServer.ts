import { randomBytes, randomUUID } from 'node:crypto';
import type { IncomingMessage, ServerResponse } from 'node:http';
import type { Plugin } from 'vite';
import { CSRF_COOKIE, SESSION_COOKIE, TEST_ORIGIN } from './fixtureConstants';

interface FixtureSession {
  readonly token: string;
  readonly csrf: string;
  readonly expiresAt: string;
}

interface FixtureJob {
  readonly id: string;
  readonly sessionToken: string;
  readonly language: string;
  readonly status: string;
  readonly phase: string;
  readonly createdAt: string;
  readonly updatedAt: string;
  readonly expiresAt: string;
}

interface RecordedRequest {
  readonly sessionCsrf: string | null;
  readonly method: string;
  readonly path: string;
  readonly status: number;
  readonly cookieHeader: string;
  readonly cookies: Record<string, string>;
  readonly origin: string;
  readonly csrfHeader: string;
}

type ResponseHeaders = Record<string, string | string[]>;

const SUPPORTED_LANGUAGES = new Set(['c', 'cpp', 'python', 'java', 'rust', 'javascript']);

function errorBody(code: string, message: string) {
  return { error: { code, message, request_id: 'fixture-request' } };
}

function parseCookies(header: string): Record<string, string> {
  const cookies: Record<string, string> = {};
  for (const part of header.split(';')) {
    const separator = part.indexOf('=');
    if (separator === -1) continue;
    const name = part.slice(0, separator).trim();
    const value = part.slice(separator + 1).trim();
    if (name && cookies[name] === undefined) cookies[name] = value;
  }
  return cookies;
}

function readBody(req: IncomingMessage): Promise<string> {
  return new Promise((resolve, reject) => {
    let body = '';
    req.setEncoding('utf8');
    req.on('data', (chunk: string) => {
      body += chunk;
      if (body.length > 2 * 1024 * 1024) {
        reject(new Error('request body too large'));
        req.destroy();
      }
    });
    req.on('end', () => resolve(body));
    req.on('error', reject);
  });
}

function sendJson(res: ServerResponse, status: number, body: unknown, headers: ResponseHeaders = {}): void {
  res.statusCode = status;
  res.setHeader('Content-Type', 'application/json; charset=utf-8');
  res.setHeader('Cache-Control', 'no-store');
  res.setHeader('X-Content-Type-Options', 'nosniff');
  for (const [name, value] of Object.entries(headers)) res.setHeader(name, value);
  res.end(JSON.stringify(body));
}

function jobMetadata(job: FixtureJob) {
  return {
    id: job.id,
    status: job.status,
    phase: job.phase,
    language: job.language,
    mock_profile: `kyro-mock-v1/${job.language}`,
    execution_mode: 'mock',
    created_at: job.createdAt,
    updated_at: job.updatedAt,
    expires_at: job.expiresAt,
    status_url: `/v1/executions/${job.id}`,
  };
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export function kyroTestFixtureApi(): Plugin {
  const sessions = new Map<string, FixtureSession>();
  const jobs = new Map<string, FixtureJob>();
  const jobsBySessionKey = new Map<string, FixtureJob>();
  const requests: RecordedRequest[] = [];

  return {
    name: 'kyro-test-fixture-api',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const handle = async () => {
          const url = new URL(req.url ?? '/', TEST_ORIGIN);

          if (url.pathname === '/__kyro_test/cookie-audit') {
            const csrf = url.searchParams.get('csrf') ?? '';
            sendJson(res, 200, {
              entries: requests.filter((entry) => entry.sessionCsrf === csrf),
            });
            return;
          }

          if (!url.pathname.startsWith('/v1/')) {
            next();
            return;
          }

          const method = req.method ?? 'GET';
          const path = url.pathname;
          const cookieHeader = typeof req.headers.cookie === 'string' ? req.headers.cookie : '';
          const cookies = parseCookies(cookieHeader);
          const origin = typeof req.headers.origin === 'string' ? req.headers.origin : '';
          const csrfHeader = typeof req.headers['x-kyro-csrf'] === 'string' ? req.headers['x-kyro-csrf'] : '';
          const rawKey = req.headers['idempotency-key'];
          const idempotencyKey = typeof rawKey === 'string' ? rawKey : '';

          const finish = (
            sessionCsrf: string | null,
            status: number,
            body: unknown,
            headers: ResponseHeaders = {},
          ) => {
            requests.push({
              sessionCsrf,
              method,
              path,
              status,
              cookieHeader,
              cookies,
              origin,
              csrfHeader,
            });
            sendJson(res, status, body, headers);
          };

          if (path === '/v1/session') {
            if (method !== 'POST') {
              finish(null, 405, errorBody('invalid_request', 'Method not allowed.'));
              return;
            }
            if (origin !== TEST_ORIGIN) {
              finish(null, 403, errorBody('origin_not_allowed', 'The request origin is not allowed.'));
              return;
            }
            const body = await readBody(req);
            if (body !== '') {
              finish(null, 400, errorBody('invalid_request', 'The request body must be empty.'));
              return;
            }
            const existingToken = cookies[SESSION_COOKIE];
            let session = existingToken ? sessions.get(existingToken) : undefined;
            if (!session) {
              const token = randomBytes(32).toString('base64url');
              session = {
                token,
                csrf: randomBytes(32).toString('base64url'),
                expiresAt: '2027-01-28T00:00:00Z',
              };
              sessions.set(token, session);
            }
            finish(
              session.csrf,
              200,
              { csrf_token: session.csrf, expires_at: session.expiresAt },
              {
                'Set-Cookie': [
                  `${SESSION_COOKIE}=${session.token}; Path=/; HttpOnly; SameSite=Strict`,
                  `${CSRF_COOKIE}=${session.csrf}; Path=/; HttpOnly; SameSite=Strict`,
                ],
              },
            );
            return;
          }

          const sessionToken = cookies[SESSION_COOKIE];
          const session = sessionToken ? sessions.get(sessionToken) : undefined;
          if (!session) {
            finish(null, 401, errorBody('unauthorized', 'An active anonymous session is required.'));
            return;
          }

          if (path === '/v1/executions' && method === 'POST') {
            if (origin !== TEST_ORIGIN) {
              finish(session.csrf, 403, errorBody('origin_not_allowed', 'The request origin is not allowed.'));
              return;
            }
            if (cookies[CSRF_COOKIE] !== session.csrf || csrfHeader !== session.csrf) {
              finish(session.csrf, 403, errorBody('csrf_invalid', 'The request could not be verified.'));
              return;
            }
            const contentType = typeof req.headers['content-type'] === 'string' ? req.headers['content-type'] : '';
            if (!contentType.startsWith('application/json')) {
              finish(
                session.csrf,
                415,
                errorBody('unsupported_media_type', 'Content-Type must be application/json.'),
              );
              return;
            }
            if (!idempotencyKey) {
              finish(session.csrf, 400, errorBody('invalid_request', 'The request is invalid.'));
              return;
            }
            const bodyText = await readBody(req);
            let parsed: unknown;
            try {
              parsed = JSON.parse(bodyText);
            } catch {
              finish(session.csrf, 400, errorBody('invalid_request', 'The request body must be valid JSON.'));
              return;
            }
            if (
              !isRecord(parsed) ||
              typeof parsed.language !== 'string' ||
              !SUPPORTED_LANGUAGES.has(parsed.language) ||
              typeof parsed.source !== 'string' ||
              parsed.source.length === 0 ||
              ('stdin' in parsed && typeof parsed.stdin !== 'string')
            ) {
              finish(session.csrf, 400, errorBody('invalid_request', 'The request is invalid.'));
              return;
            }
            const replayKey = `${session.token}\0${idempotencyKey}`;
            const existingJob = jobsBySessionKey.get(replayKey);
            if (existingJob) {
              finish(session.csrf, 200, jobMetadata(existingJob), { 'Idempotency-Replayed': 'true' });
              return;
            }
            const timestamp = '2026-12-29T00:00:00Z';
            const job: FixtureJob = {
              id: randomUUID(),
              sessionToken: session.token,
              language: parsed.language,
              status: 'queued',
              phase: 'queue',
              createdAt: timestamp,
              updatedAt: timestamp,
              expiresAt: '2027-01-28T00:00:00Z',
            };
            jobs.set(job.id, job);
            jobsBySessionKey.set(replayKey, job);
            finish(session.csrf, 202, jobMetadata(job));
            return;
          }

          const jobPath = /^\/v1\/executions\/([^/]+)$/.exec(path);
          if (jobPath && method === 'GET') {
            const job = jobs.get(jobPath[1] ?? '');
            if (!job || job.sessionToken !== session.token) {
              finish(session.csrf, 404, errorBody('not_found', 'The requested resource was not found.'));
              return;
            }
            finish(session.csrf, 200, jobMetadata(job));
            return;
          }

          finish(session.csrf, 404, errorBody('not_found', 'The requested resource was not found.'));
        };

        void handle().catch(() => {
          if (!res.headersSent) {
            sendJson(res, 500, errorBody('internal_error', 'The request could not be completed.'));
          } else {
            res.end();
          }
        });
      });
    },
  };
}
