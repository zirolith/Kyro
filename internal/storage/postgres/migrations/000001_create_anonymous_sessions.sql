CREATE TABLE anonymous_sessions (
    id UUID PRIMARY KEY,
    token_hash BYTEA NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT anonymous_sessions_token_hash_nonempty CHECK (octet_length(token_hash) > 0),
    CONSTRAINT anonymous_sessions_expiry_after_creation CHECK (expires_at > created_at)
);

CREATE INDEX anonymous_sessions_expires_at_idx ON anonymous_sessions (expires_at);
