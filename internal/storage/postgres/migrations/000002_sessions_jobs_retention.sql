ALTER TABLE anonymous_sessions
    ADD COLUMN revoked_at TIMESTAMPTZ,
    ADD CONSTRAINT anonymous_sessions_revoked_after_creation
        CHECK (revoked_at IS NULL OR revoked_at >= created_at);

DROP INDEX anonymous_sessions_expires_at_idx;
CREATE INDEX anonymous_sessions_expires_at_id_idx
    ON anonymous_sessions (expires_at, id);
CREATE INDEX anonymous_sessions_revoked_at_id_idx
    ON anonymous_sessions (revoked_at, id)
    WHERE revoked_at IS NOT NULL;

CREATE TABLE execution_jobs (
    id UUID PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES anonymous_sessions (id) ON DELETE RESTRICT,
    idempotency_key_hash BYTEA NOT NULL,
    request_fingerprint BYTEA NOT NULL,
    language_id TEXT NOT NULL,
    resolved_mock_profile TEXT NOT NULL,
    status TEXT NOT NULL,
    phase TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    cancel_requested_at TIMESTAMPTZ,
    CONSTRAINT execution_jobs_idempotency_key_hash_length
        CHECK (octet_length(idempotency_key_hash) = 32),
    CONSTRAINT execution_jobs_request_fingerprint_length
        CHECK (octet_length(request_fingerprint) = 32),
    CONSTRAINT execution_jobs_language_valid
        CHECK (language_id IN ('c', 'cpp', 'python', 'java', 'rust', 'javascript')),
    CONSTRAINT execution_jobs_mock_profile_nonempty
        CHECK (char_length(resolved_mock_profile) BETWEEN 1 AND 128),
    CONSTRAINT execution_jobs_status_valid
        CHECK (status IN (
            'queued',
            'mock_processing',
            'cancel_requested',
            'completed',
            'cancelled',
            'infrastructure_failed'
        )),
    CONSTRAINT execution_jobs_phase_valid
        CHECK (phase IN ('queue', 'mock_processing', 'cleanup')),
    CONSTRAINT execution_jobs_status_phase_consistent
        CHECK (
            (status = 'queued' AND phase = 'queue')
            OR (status = 'mock_processing' AND phase = 'mock_processing')
            OR (status IN ('cancel_requested', 'completed', 'cancelled', 'infrastructure_failed')
                AND phase = 'cleanup')
        ),
    CONSTRAINT execution_jobs_expiry_after_creation
        CHECK (expires_at > created_at),
    CONSTRAINT execution_jobs_updated_after_creation
        CHECK (updated_at >= created_at),
    CONSTRAINT execution_jobs_started_after_creation
        CHECK (started_at IS NULL OR started_at >= created_at),
    CONSTRAINT execution_jobs_finished_after_creation
        CHECK (finished_at IS NULL OR finished_at >= created_at),
    CONSTRAINT execution_jobs_cancel_requested_after_creation
        CHECK (cancel_requested_at IS NULL OR cancel_requested_at >= created_at),
    CONSTRAINT execution_jobs_terminal_has_finished_at
        CHECK (
            (status IN ('completed', 'cancelled', 'infrastructure_failed'))
            = (finished_at IS NOT NULL)
        ),
    CONSTRAINT execution_jobs_session_idempotency_key_unique
        UNIQUE (session_id, idempotency_key_hash)
);

CREATE INDEX execution_jobs_expires_at_id_idx
    ON execution_jobs (expires_at, id);
CREATE INDEX execution_jobs_session_status_id_idx
    ON execution_jobs (session_id, status, id);
