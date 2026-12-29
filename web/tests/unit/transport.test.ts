import { describe, expect, it, vi } from 'vitest';
import { createFetchTransport } from '../../src/shared/api/transport';

function jsonResponse(body: unknown, status = 200, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

describe('same-origin fetch transport', () => {
  it('uses relative /v1 paths with same-origin credentials and no-store caching', async () => {
    const fetchImpl = vi.fn(async () => jsonResponse({ ok: true }));
    const transport = createFetchTransport({ fetchImpl: fetchImpl as unknown as typeof fetch });

    const result = await transport.send({
      method: 'POST',
      path: '/v1/executions',
      headers: { 'Content-Type': 'application/json', 'X-Kyro-CSRF': 'csrf', 'Idempotency-Key': 'key' },
      body: '{"language":"python","source":"x","stdin":""}',
      timeoutMs: 1000,
    });

    expect(result.ok).toBe(true);
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    const [input, init] = fetchImpl.mock.calls[0] as unknown as [string, RequestInit];
    expect(input).toBe('/v1/executions');
    expect(init).toMatchObject({
      method: 'POST',
      credentials: 'same-origin',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json', 'X-Kyro-CSRF': 'csrf', 'Idempotency-Key': 'key' },
      body: '{"language":"python","source":"x","stdin":""}',
    });
    expect(init.headers).not.toHaveProperty('Origin');
    expect(init.headers).not.toHaveProperty('Cookie');
  });

  it('rejects non-API or protocol-relative paths before fetch', async () => {
    const fetchImpl = vi.fn();
    const transport = createFetchTransport({ fetchImpl: fetchImpl as unknown as typeof fetch });
    for (const path of ['/other', 'https://example.test/v1/session', '//evil.test/v1/session']) {
      const result = await transport.send({ method: 'GET', path, timeoutMs: 100 });
      expect(result).toEqual({
        ok: false,
        error: { kind: 'contract', reason: 'invalid_request_path', retryable: false },
      });
    }
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it('maps network failures and invalid JSON to safe failures', async () => {
    const network = createFetchTransport({
      fetchImpl: (async () => {
        throw new Error('socket secret');
      }) as unknown as typeof fetch,
    });
    expect(await network.send({ method: 'GET', path: '/v1/executions/x', timeoutMs: 100 })).toEqual({
      ok: false,
      error: { kind: 'network', retryable: true },
    });

    const invalidJson = createFetchTransport({
      fetchImpl: (async () => new Response('<html>secret</html>', { status: 502 })) as unknown as typeof fetch,
    });
    expect(await invalidJson.send({ method: 'GET', path: '/v1/executions/x', timeoutMs: 100 })).toEqual({
      ok: false,
      error: { kind: 'contract', reason: 'invalid_json_response', retryable: false },
    });
  });

  it('times out and aborts fetch, including while reading the body', async () => {
    const timeoutFetch = ((_input: string, init?: RequestInit) =>
      new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      })) as unknown as typeof fetch;
    const transport = createFetchTransport({ fetchImpl: timeoutFetch });
    expect(await transport.send({ method: 'GET', path: '/v1/executions/x', timeoutMs: 10 })).toEqual({
      ok: false,
      error: { kind: 'timeout', retryable: true },
    });

    const caller = new AbortController();
    const pending = transport.send({ method: 'GET', path: '/v1/executions/x', timeoutMs: 1000, signal: caller.signal });
    caller.abort();
    expect(await pending).toEqual({ ok: false, error: { kind: 'aborted', retryable: false } });
  });
});
