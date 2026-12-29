import { LANGUAGES, type LanguageId } from '../../../shared/api/contracts';

export const DRAFT_RECORD_SCHEMA_VERSION = 1 as const;

export interface DraftRecordV1 {
  language: LanguageId;
  source: string;
  schemaVersion: typeof DRAFT_RECORD_SCHEMA_VERSION;
  updatedAt: number;
}

export type StoredDraftParse =
  | { kind: 'current'; record: DraftRecordV1 }
  | { kind: 'legacy'; migrated: DraftRecordV1 }
  | { kind: 'newer'; recordVersion: number }
  | { kind: 'corrupt' };

export function isLanguageId(value: unknown): value is LanguageId {
  return typeof value === 'string' && (LANGUAGES as readonly string[]).includes(value);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function hasExactKeys(value: Record<string, unknown>, keys: readonly string[]): boolean {
  const actual = Object.keys(value);
  return actual.length === keys.length && keys.every((key) => Object.hasOwn(value, key));
}

export function parseStoredDraft(value: unknown, expectedLanguage: LanguageId): StoredDraftParse {
  if (!isRecord(value) || value.language !== expectedLanguage) return { kind: 'corrupt' };

  if (typeof value.schemaVersion === 'number' && Number.isInteger(value.schemaVersion)) {
    if (value.schemaVersion > DRAFT_RECORD_SCHEMA_VERSION) {
      return { kind: 'newer', recordVersion: value.schemaVersion };
    }
    if (value.schemaVersion !== DRAFT_RECORD_SCHEMA_VERSION) return { kind: 'corrupt' };
    if (
      !hasExactKeys(value, ['language', 'source', 'schemaVersion', 'updatedAt']) ||
      typeof value.source !== 'string' ||
      typeof value.updatedAt !== 'number' ||
      !Number.isFinite(value.updatedAt) ||
      value.updatedAt < 0
    ) {
      return { kind: 'corrupt' };
    }
    return {
      kind: 'current',
      record: {
        language: expectedLanguage,
        source: value.source,
        schemaVersion: DRAFT_RECORD_SCHEMA_VERSION,
        updatedAt: value.updatedAt,
      },
    };
  }

  if (
    hasExactKeys(value, ['language', 'source', 'updatedAt']) &&
    typeof value.source === 'string' &&
    typeof value.updatedAt === 'number' &&
    Number.isFinite(value.updatedAt) &&
    value.updatedAt >= 0
  ) {
    return {
      kind: 'legacy',
      migrated: {
        language: expectedLanguage,
        source: value.source,
        schemaVersion: DRAFT_RECORD_SCHEMA_VERSION,
        updatedAt: value.updatedAt,
      },
    };
  }

  return { kind: 'corrupt' };
}
