import { SESSION_TIMEOUT_MS, type SessionResponse } from './contracts';
import { decodeSessionResponse } from './decoders';
import { interpretHttpStatus, type ApiOutcome } from './errors';
import type { Transport } from './transport';

export interface SessionClient {
  bootstrap(options?: { signal?: AbortSignal }): Promise<ApiOutcome<SessionResponse>>;
}

class HttpSessionClient implements SessionClient {
  constructor(private readonly transport: Transport) {}

  async bootstrap(options: { signal?: AbortSignal } = {}): Promise<ApiOutcome<SessionResponse>> {
    const result = await this.transport.send({
      method: 'POST',
      path: '/v1/session',
      timeoutMs: SESSION_TIMEOUT_MS,
      ...(options.signal ? { signal: options.signal } : {}),
    });
    if (!result.ok) return { ok: false, error: result.error };

    const { response } = result;
    const status = interpretHttpStatus(response, [200]);
    if (!status.ok) return status;
    const decoded = decodeSessionResponse(response.body);
    if (!decoded.ok) {
      return { ok: false, error: { kind: 'contract', reason: decoded.reason, retryable: false } };
    }
    return { ok: true, value: decoded.value, status: 200, replayed: false };
  }
}

export function createSessionClient(transport: Transport): SessionClient {
  return new HttpSessionClient(transport);
}
