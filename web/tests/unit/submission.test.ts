import { describe, expect, it } from 'vitest';
import {
  bindSubmissionSession,
  createSubmissionSnapshot,
  serializeSubmission,
  submissionSessionBinding,
} from '../../src/features/execution/submission';

describe('immutable submission snapshots', () => {
  it('freezes the key and canonical payload fields for deterministic retries', () => {
    const snapshot = createSubmissionSnapshot(
      { language: 'python', source: 'print(1)\n', stdin: 'hello\n' },
      { keyGenerator: () => 'key-123' },
    );
    expect(Object.isFrozen(snapshot)).toBe(true);
    expect(snapshot).toEqual({
      language: 'python',
      source: 'print(1)\n',
      stdin: 'hello\n',
      idempotencyKey: 'key-123',
    });
    expect(serializeSubmission(snapshot)).toBe(
      '{"language":"python","source":"print(1)\\n","stdin":"hello\\n"}',
    );
    expect(() => {
      // @ts-expect-error verifying runtime immutability
      snapshot.source = 'mutated';
    }).toThrow(TypeError);
    expect(serializeSubmission(snapshot)).toBe(
      '{"language":"python","source":"print(1)\\n","stdin":"hello\\n"}',
    );
  });

  it('binds a session fingerprint in memory without changing the frozen snapshot payload', () => {
    const snapshot = createSubmissionSnapshot(
      { language: 'python', source: 'print(1)\n', stdin: 'hello\n' },
      { keyGenerator: () => 'key-bound' },
    );
    const fingerprint = { csrfToken: 'csrf-token', expiresAt: '2027-01-28T00:00:00Z' };

    expect(submissionSessionBinding(snapshot)).toBeNull();
    expect(bindSubmissionSession(snapshot, fingerprint)).toEqual(fingerprint);
    expect(submissionSessionBinding(snapshot)).toEqual(fingerprint);
    expect(bindSubmissionSession(snapshot, { csrfToken: 'other', expiresAt: '2028-01-28T00:00:00Z' })).toEqual(
      fingerprint,
    );
    expect(Object.isFrozen(snapshot)).toBe(true);
    expect(Object.keys(snapshot).sort()).toEqual(['idempotencyKey', 'language', 'source', 'stdin']);
    expect(serializeSubmission(snapshot)).toBe(
      '{"language":"python","source":"print(1)\\n","stdin":"hello\\n"}',
    );
  });

  it('normalizes omitted stdin to an empty string without a new key', () => {
    const snapshot = createSubmissionSnapshot(
      { language: 'c', source: 'int main(void) { return 0; }' },
      { keyGenerator: () => 'key-abc' },
    );
    expect(snapshot.stdin).toBe('');
    expect(snapshot.idempotencyKey).toBe('key-abc');
  });

  it('rejects unusable idempotency keys', () => {
    for (const key of ['', 'has space', 'x'.repeat(129), 'non-ascii-\u00e9']) {
      expect(() =>
        createSubmissionSnapshot({ language: 'rust', source: 'fn main() {}' }, { keyGenerator: () => key }),
      ).toThrow();
    }
  });
});
