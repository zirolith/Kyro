import { randomBytes } from 'node:crypto';
import type { BrowserContext, Route } from '@playwright/test';
import { CSRF_COOKIE, SESSION_COOKIE, TEST_ORIGIN } from './fixtureConstants';

export { CSRF_COOKIE, SESSION_COOKIE, TEST_ORIGIN };

export interface SessionCalls {
  requests: number;
  concurrent: number;
  maxConcurrent: number;
  sessionsCreated: number;
  methods: string[];
  origins: string[];
  bodies: string[];
}

export interface SessionApiOptions {
  beforeResponse?: (callNumber: number, route: Route) => Promise<void> | void;
}

export interface InstalledSessionApi {
  calls: SessionCalls;
  csrfForToken(token: string): string | undefined;
  sessionCount(): number;
}

export async function installSessionApi(
  context: BrowserContext,
  options: SessionApiOptions = {},
): Promise<InstalledSessionApi> {
  const sessions = new Map<string, { csrf: string; expiresAt: string }>();
  const calls: SessionCalls = {
    requests: 0,
    concurrent: 0,
    maxConcurrent: 0,
    sessionsCreated: 0,
    methods: [],
    origins: [],
    bodies: [],
  };

  const fulfillJson = async (route: Route, status: number, body: unknown) => {
    await route.fulfill({
      status,
      contentType: 'application/json; charset=utf-8',
      headers: { 'Cache-Control': 'no-store' },
      body: JSON.stringify(body),
    });
  };

  await context.route('**/v1/session', async (route) => {
    const callNumber = ++calls.requests;
    calls.concurrent += 1;
    calls.maxConcurrent = Math.max(calls.maxConcurrent, calls.concurrent);
    try {
      calls.methods.push(route.request().method());
      calls.origins.push(route.request().headers()['origin'] ?? '');
      calls.bodies.push(route.request().postData() ?? '');
      if (route.request().method() !== 'POST') {
        await fulfillJson(route, 405, { error: { code: 'invalid_request', message: 'method', request_id: 'r' } });
        return;
      }
      if (route.request().headers()['origin'] !== TEST_ORIGIN) {
        await fulfillJson(route, 403, {
          error: {
            code: 'origin_not_allowed',
            message: 'The request origin is not allowed.',
            request_id: 'r',
          },
        });
        return;
      }
      if ((route.request().postData() ?? '') !== '') {
        await fulfillJson(route, 400, {
          error: { code: 'invalid_request', message: 'The request body must be empty.', request_id: 'r' },
        });
        return;
      }
      await options.beforeResponse?.(callNumber, route);
      // WebKit does not expose the Cookie header on Playwright-intercepted
      // requests. These route-based tests use the browser cookie jar; the
      // fixture server test verifies actual Cookie headers from a real server.
      const jar = await context.cookies(TEST_ORIGIN);
      const existingToken = jar.find((cookie) => cookie.name === SESSION_COOKIE)?.value;
      let session = existingToken ? sessions.get(existingToken) : undefined;
      const token = existingToken && session ? existingToken : randomBytes(32).toString('base64url');
      if (!session) {
        session = {
          csrf: randomBytes(32).toString('base64url'),
          expiresAt: '2027-01-28T00:00:00Z',
        };
        sessions.set(token, session);
        calls.sessionsCreated += 1;
      }
      await context.addCookies([
        {
          name: SESSION_COOKIE,
          value: token,
          url: `${TEST_ORIGIN}/`,
          httpOnly: true,
          sameSite: 'Strict',
          secure: false,
        },
        {
          name: CSRF_COOKIE,
          value: session.csrf,
          url: `${TEST_ORIGIN}/`,
          httpOnly: true,
          sameSite: 'Strict',
          secure: false,
        },
      ]);
      await fulfillJson(route, 200, { csrf_token: session.csrf, expires_at: session.expiresAt });
    } finally {
      calls.concurrent -= 1;
    }
  });

  return {
    calls,
    csrfForToken(token: string) {
      return sessions.get(token)?.csrf;
    },
    sessionCount() {
      return sessions.size;
    },
  };
}

export async function openHarness(context: BrowserContext) {
  const page = await context.newPage();
  await page.goto('/tests/browser/harness.html');
  await page.waitForFunction(() => Boolean(window.__kyroTest));
  return page;
}
