import { MAX_IDEMPOTENCY_KEY_BYTES, type LanguageId } from '../../shared/api/contracts';
import type { SessionFingerprint } from '../session/types';

export interface SubmissionInput {
  language: LanguageId;
  source: string;
  stdin?: string;
}

export interface SubmissionSnapshot {
  readonly language: LanguageId;
  readonly source: string;
  readonly stdin: string;
  readonly idempotencyKey: string;
}

export interface SubmissionSnapshotOptions {
  keyGenerator?: () => string;
}

const PRINTABLE_ASCII = /^[\x21-\x7e]+$/;
// Session identity stays in memory only and is never serialized or persisted.
const sessionBindings = new WeakMap<SubmissionSnapshot, SessionFingerprint>();

export function generateIdempotencyKey(): string {
  const cryptoApi = globalThis.crypto;
  if (typeof cryptoApi?.randomUUID === 'function') {
    return cryptoApi.randomUUID();
  }
  if (typeof cryptoApi?.getRandomValues === 'function') {
    const bytes = new Uint8Array(24);
    cryptoApi.getRandomValues(bytes);
    return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
  }
  throw new Error('A secure random source is required to create an idempotency key.');
}

export function createSubmissionSnapshot(
  input: SubmissionInput,
  options: SubmissionSnapshotOptions = {},
): SubmissionSnapshot {
  const idempotencyKey = (options.keyGenerator ?? generateIdempotencyKey)();
  if (
    idempotencyKey.length === 0 ||
    idempotencyKey.length > MAX_IDEMPOTENCY_KEY_BYTES ||
    !PRINTABLE_ASCII.test(idempotencyKey)
  ) {
    throw new Error('Idempotency key must be 1 to 128 printable ASCII characters.');
  }
  return Object.freeze({
    language: input.language,
    source: input.source,
    stdin: input.stdin ?? '',
    idempotencyKey,
  });
}

export function serializeSubmission(snapshot: SubmissionSnapshot): string {
  return JSON.stringify({
    language: snapshot.language,
    source: snapshot.source,
    stdin: snapshot.stdin,
  });
}

export function submissionSessionBinding(snapshot: SubmissionSnapshot): SessionFingerprint | null {
  return sessionBindings.get(snapshot) ?? null;
}

export function bindSubmissionSession(
  snapshot: SubmissionSnapshot,
  fingerprint: SessionFingerprint,
): SessionFingerprint {
  const existing = sessionBindings.get(snapshot);
  if (existing) return existing;
  const binding = Object.freeze({
    csrfToken: fingerprint.csrfToken,
    expiresAt: fingerprint.expiresAt,
  });
  sessionBindings.set(snapshot, binding);
  return binding;
}
