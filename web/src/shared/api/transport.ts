import type { ApiFailure } from './errors';

export interface TransportRequest {
  method: 'GET' | 'POST' | 'DELETE';
  path: string;
  headers?: Record<string, string>;
  body?: string;
  signal?: AbortSignal;
  timeoutMs: number;
}

export interface TransportResponse {
  status: number;
  headers: Headers;
  body: unknown;
}

export type TransportResult =
  | { ok: true; response: TransportResponse }
  | { ok: false; error: ApiFailure };

export interface Transport {
  send(request: TransportRequest): Promise<TransportResult>;
}

export interface FetchTransportOptions {
  fetchImpl?: typeof fetch;
}

class FetchTransport implements Transport {
  private readonly fetchImpl: typeof fetch;

  constructor(options: FetchTransportOptions) {
    this.fetchImpl = options.fetchImpl ?? globalThis.fetch.bind(globalThis);
  }

  async send(request: TransportRequest): Promise<TransportResult> {
    if (!request.path.startsWith('/v1/') || request.path.startsWith('//')) {
      return { ok: false, error: { kind: 'contract', reason: 'invalid_request_path', retryable: false } };
    }
    if (request.signal?.aborted) {
      return { ok: false, error: { kind: 'aborted', retryable: false } };
    }

    const controller = new AbortController();
    let timedOut = false;
    let abortedByCaller = false;
    const onCallerAbort = () => {
      abortedByCaller = true;
      controller.abort();
    };
    const timeout = setTimeout(() => {
      timedOut = true;
      controller.abort();
    }, request.timeoutMs);
    request.signal?.addEventListener('abort', onCallerAbort, { once: true });

    try {
      const init: RequestInit = {
        method: request.method,
        credentials: 'same-origin',
        cache: 'no-store',
        signal: controller.signal,
      };
      if (request.headers) init.headers = request.headers;
      if (request.body !== undefined) init.body = request.body;
      const response = await this.fetchImpl(request.path, init);
      const text = await response.text();
      clearTimeout(timeout);
      request.signal?.removeEventListener('abort', onCallerAbort);
      if (text.length === 0) {
        return { ok: false, error: { kind: 'contract', reason: 'empty_response_body', retryable: false } };
      }
      let body: unknown;
      try {
        body = JSON.parse(text) as unknown;
      } catch {
        return { ok: false, error: { kind: 'contract', reason: 'invalid_json_response', retryable: false } };
      }
      return {
        ok: true,
        response: {
          status: response.status,
          headers: new Headers(response.headers),
          body,
        },
      };
    } catch {
      if (timedOut) return { ok: false, error: { kind: 'timeout', retryable: true } };
      if (abortedByCaller || request.signal?.aborted) {
        return { ok: false, error: { kind: 'aborted', retryable: false } };
      }
      return { ok: false, error: { kind: 'network', retryable: true } };
    } finally {
      clearTimeout(timeout);
      request.signal?.removeEventListener('abort', onCallerAbort);
    }
  }
}

export function createFetchTransport(options: FetchTransportOptions = {}): Transport {
  return new FetchTransport(options);
}
