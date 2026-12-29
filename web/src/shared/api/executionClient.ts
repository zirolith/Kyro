import type {
  SessionCoordinator,
  SessionFailure,
  SessionFingerprint,
  SessionReady,
} from '../../features/session/types';
import {
  CANCEL_EXECUTION_TIMEOUT_MS,
  GET_EXECUTION_TIMEOUT_MS,
  SUBMIT_TIMEOUT_MS,
  isTerminalStatus,
  type JobMetadata,
} from './contracts';
import { decodeJobMetadata } from './decoders';
import { interpretHttpStatus, type ApiFailure } from './errors';
import type { Transport, TransportResponse } from './transport';
import {
  bindSubmissionSession,
  serializeSubmission,
  submissionSessionBinding,
  type SubmissionSnapshot,
} from '../../features/execution/submission';

export type AmbiguousCause = 'network' | 'timeout' | 'aborted' | 'unverifiable';

export type SubmitOutcome =
  | { kind: 'accepted'; job: JobMetadata }
  | { kind: 'replayed'; job: JobMetadata }
  | { kind: 'ambiguous'; cause: AmbiguousCause }
  | { kind: 'session_expired' }
  | { kind: 'session_changed' }
  | { kind: 'session_unavailable'; failure: SessionFailure }
  | { kind: 'rejected'; error: ApiFailure };

export type GetExecutionOutcome =
  | { kind: 'success'; job: JobMetadata }
  | { kind: 'failure'; error: ApiFailure };

export type CancelOutcome =
  | { kind: 'confirmed'; job: JobMetadata }
  | { kind: 'ambiguous'; cause: AmbiguousCause }
  | { kind: 'session_expired' }
  | { kind: 'session_changed' }
  | { kind: 'session_unavailable'; failure: SessionFailure }
  | { kind: 'rejected'; error: ApiFailure };

export interface ExecutionClient {
  submit(snapshot: SubmissionSnapshot, options?: { signal?: AbortSignal }): Promise<SubmitOutcome>;
  getExecution(jobId: string, options?: { signal?: AbortSignal }): Promise<GetExecutionOutcome>;
  cancelExecution(jobId: string, options?: { signal?: AbortSignal }): Promise<CancelOutcome>;
}

function failureToAmbiguousCause(error: ApiFailure): AmbiguousCause {
  if (error.kind === 'network' || error.kind === 'timeout' || error.kind === 'aborted') {
    return error.kind;
  }
  return 'unverifiable';
}

function isCsrfInvalid(error: ApiFailure): boolean {
  return error.kind === 'http' && error.code === 'csrf_invalid';
}

function isUnauthorized(error: ApiFailure): boolean {
  return error.kind === 'http' && error.code === 'unauthorized';
}

function isTransportResponse(value: ApiFailure | TransportResponse): value is TransportResponse {
  return 'headers' in value && 'body' in value;
}

function failedHttpFromResponse(response: TransportResponse): ApiFailure | null {
  const status = interpretHttpStatus(response, []);
  return status.ok ? null : status.error;
}

function decodeJob(response: TransportResponse): JobMetadata | null {
  const decoded = decodeJobMetadata(response.body);
  return decoded.ok ? decoded.value : null;
}

function fingerprint(session: SessionFingerprint): SessionFingerprint {
  return { csrfToken: session.csrfToken, expiresAt: session.expiresAt };
}

function sameFingerprint(a: SessionFingerprint, b: SessionFingerprint): boolean {
  return a.csrfToken === b.csrfToken && a.expiresAt === b.expiresAt;
}

function isPotentiallyCommittedSubmitError(error: ApiFailure): boolean {
  return (
    error.kind === 'http' &&
    (error.code === 'internal_error' || error.code === 'service_unavailable')
  );
}

function isReplayed(response: TransportResponse): boolean {
  return response.headers.get('idempotency-replayed') === 'true';
}

class HttpExecutionClient implements ExecutionClient {
  constructor(
    private readonly transport: Transport,
    private readonly session: SessionCoordinator,
  ) {}

  async submit(snapshot: SubmissionSnapshot, options: { signal?: AbortSignal } = {}): Promise<SubmitOutcome> {
    const existingBinding = submissionSessionBinding(snapshot);
    let session: SessionReady;
    let binding: SessionFingerprint;

    if (existingBinding) {
      const available = this.session.current();
      if (!available || !sameFingerprint(fingerprint(available), existingBinding)) {
        return { kind: 'session_changed' };
      }
      session = available;
      binding = existingBinding;
    } else {
      const ensured = await this.session.ensure(options.signal);
      if (!ensured.ok) return { kind: 'session_unavailable', failure: ensured };
      const ensuredFingerprint = fingerprint(ensured);
      const available = this.session.current();
      if (!available || !sameFingerprint(fingerprint(available), ensuredFingerprint)) {
        return { kind: 'session_changed' };
      }
      binding = bindSubmissionSession(snapshot, ensuredFingerprint);
      if (!sameFingerprint(binding, ensuredFingerprint)) {
        return { kind: 'session_changed' };
      }
      session = available;
    }

    const first = await this.sendSubmit(snapshot, session, options.signal);
    if (!isTransportResponse(first) && isCsrfInvalid(first)) {
      const recovered = await this.session.recoverAfterCsrfFailure(binding, options.signal);
      if (!recovered.ok) {
        return recovered.kind === 'session_changed'
          ? { kind: 'session_changed' }
          : { kind: 'session_unavailable', failure: recovered };
      }
      if (!sameFingerprint(fingerprint(recovered), binding)) {
        return { kind: 'session_changed' };
      }
      const active = this.session.current();
      if (!active || !sameFingerprint(fingerprint(active), binding)) {
        return { kind: 'session_changed' };
      }
      return this.handleSubmitTransport(await this.sendSubmit(snapshot, active, options.signal));
    }
    return this.handleSubmitTransport(first);
  }

  async getExecution(jobId: string, options: { signal?: AbortSignal } = {}): Promise<GetExecutionOutcome> {
    const result = await this.transport.send({
      method: 'GET',
      path: `/v1/executions/${encodeURIComponent(jobId)}`,
      timeoutMs: GET_EXECUTION_TIMEOUT_MS,
      ...(options.signal ? { signal: options.signal } : {}),
    });
    if (!result.ok) return { kind: 'failure', error: result.error };

    const { response } = result;
    if (response.status === 401) {
      this.session.invalidate();
    }
    const status = interpretHttpStatus(response, [200]);
    if (!status.ok) return { kind: 'failure', error: status.error };
    const job = decodeJob(response);
    if (!job) {
      return { kind: 'failure', error: { kind: 'contract', reason: 'invalid_job_metadata', retryable: false } };
    }
    return { kind: 'success', job };
  }

  async cancelExecution(jobId: string, options: { signal?: AbortSignal } = {}): Promise<CancelOutcome> {
    const cached = this.session.current();
    if (!cached) return { kind: 'session_expired' };

    const first = await this.sendCancel(jobId, cached, options.signal);
    if (!isTransportResponse(first) && isCsrfInvalid(first)) {
      const recovered = await this.session.recoverAfterCsrfFailure(fingerprint(cached), options.signal);
      if (!recovered.ok) {
        return recovered.kind === 'session_changed'
          ? { kind: 'session_changed' }
          : { kind: 'session_unavailable', failure: recovered };
      }
      return this.handleCancelTransport(await this.sendCancel(jobId, recovered, options.signal));
    }
    return this.handleCancelTransport(first);
  }

  private async sendSubmit(
    snapshot: SubmissionSnapshot,
    session: SessionReady,
    signal?: AbortSignal,
  ): Promise<ApiFailure | TransportResponse> {
    const result = await this.transport.send({
      method: 'POST',
      path: '/v1/executions',
      headers: {
        'Content-Type': 'application/json',
        'X-Kyro-CSRF': session.csrfToken,
        'Idempotency-Key': snapshot.idempotencyKey,
      },
      body: serializeSubmission(snapshot),
      timeoutMs: SUBMIT_TIMEOUT_MS,
      ...(signal ? { signal } : {}),
    });
    if (!result.ok) return result.error;
    const response = result.response;
    if (response.status === 200 || response.status === 202) return response;
    const error = failedHttpFromResponse(response);
    if (!error) return response;
    if (isUnauthorized(error)) {
      this.session.invalidate();
      return error;
    }
    return error;
  }

  private handleSubmitTransport(
    value: ApiFailure | TransportResponse,
  ): SubmitOutcome {
    if (!isTransportResponse(value)) {
      if (isUnauthorized(value)) return { kind: 'session_expired' };
      if (isPotentiallyCommittedSubmitError(value)) {
        return { kind: 'ambiguous', cause: 'unverifiable' };
      }
      if (value.kind === 'http') return { kind: 'rejected', error: value };
      return { kind: 'ambiguous', cause: failureToAmbiguousCause(value) };
    }
    const response = value;
    if (response.status === 202 || response.status === 200) {
      const job = decodeJob(response);
      if (!job) return { kind: 'ambiguous', cause: 'unverifiable' };
      if (response.status === 202) return { kind: 'accepted', job };
      if (!isReplayed(response)) return { kind: 'ambiguous', cause: 'unverifiable' };
      return { kind: 'replayed', job };
    }
    const error = failedHttpFromResponse(response);
    if (!error) return { kind: 'ambiguous', cause: 'unverifiable' };
    if (isUnauthorized(error)) return { kind: 'session_expired' };
    if (isPotentiallyCommittedSubmitError(error)) {
      return { kind: 'ambiguous', cause: 'unverifiable' };
    }
    if (isCsrfInvalid(error)) return { kind: 'rejected', error };
    return { kind: 'rejected', error };
  }

  private async sendCancel(
    jobId: string,
    session: SessionReady,
    signal?: AbortSignal,
  ): Promise<ApiFailure | TransportResponse> {
    const result = await this.transport.send({
      method: 'DELETE',
      path: `/v1/executions/${encodeURIComponent(jobId)}`,
      headers: {
        'X-Kyro-CSRF': session.csrfToken,
      },
      timeoutMs: CANCEL_EXECUTION_TIMEOUT_MS,
      ...(signal ? { signal } : {}),
    });
    if (!result.ok) return result.error;
    const response = result.response;
    if (response.status === 200 || response.status === 202) return response;
    const error = failedHttpFromResponse(response);
    if (!error) return response;
    if (isUnauthorized(error)) {
      this.session.invalidate();
      return error;
    }
    return error;
  }

  private handleCancelTransport(value: ApiFailure | TransportResponse): CancelOutcome {
    if (!isTransportResponse(value)) {
      if (isUnauthorized(value)) return { kind: 'session_expired' };
      if (value.kind === 'http') return { kind: 'rejected', error: value };
      return { kind: 'ambiguous', cause: failureToAmbiguousCause(value) };
    }
    const response = value;
    if (response.status === 200 || response.status === 202) {
      const job = decodeJob(response);
      if (!job) return { kind: 'ambiguous', cause: 'unverifiable' };
      return { kind: 'confirmed', job };
    }
    const error = failedHttpFromResponse(response);
    if (!error) return { kind: 'ambiguous', cause: 'unverifiable' };
    if (isUnauthorized(error)) return { kind: 'session_expired' };
    if (isCsrfInvalid(error)) return { kind: 'rejected', error };
    return { kind: 'rejected', error };
  }
}

export function createExecutionClient(transport: Transport, session: SessionCoordinator): ExecutionClient {
  return new HttpExecutionClient(transport, session);
}

export function isTerminalJob(job: JobMetadata): boolean {
  return isTerminalStatus(job.status);
}
