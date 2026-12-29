import type { LanguageId } from '../../../shared/api/contracts';

export type DraftLoadOutcome =
  | { status: 'found'; source: string; updatedAt: number; generation: number; migrated?: boolean }
  | { status: 'not_found'; generation: number }
  | { status: 'corrupt'; generation: number }
  | { status: 'newer_schema'; generation: number; recordVersion: number }
  | { status: 'unavailable' };

export type DraftSaveOutcome =
  | { status: 'saved'; generation: number; updatedAt: number }
  | { status: 'cleared_elsewhere'; generation: number }
  | { status: 'newer_schema' }
  | { status: 'quota_exceeded' }
  | { status: 'unavailable' };

export type DraftClearOutcome =
  | { status: 'cleared'; generation: number }
  | { status: 'unavailable' };

export interface DraftStore {
  load(language: LanguageId): Promise<DraftLoadOutcome>;
  save(language: LanguageId, source: string, expectedGeneration: number): Promise<DraftSaveOutcome>;
  clearAll(): Promise<DraftClearOutcome>;
}
