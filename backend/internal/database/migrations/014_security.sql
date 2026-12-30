-- A disabled account keeps its trips but can no longer sign in.
ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;

-- Authenticator app of an account, pending while enabled_at is empty. The
-- secret is encrypted (auth.encryption_key); last_step refuses a code twice.
CREATE TABLE user_two_factor (
    user_id    TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    secret     BLOB NOT NULL,
    last_step  INTEGER NOT NULL DEFAULT 0,
    enabled_at TEXT NOT NULL DEFAULT ''
);

-- Unused recovery codes. Only a hash is kept; a code is deleted once used.
CREATE TABLE recovery_codes (
    user_id   TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    PRIMARY KEY (user_id, code_hash)
);

-- The single sign-on identity of an account (one at most).
CREATE TABLE user_identities (
    user_id    TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    issuer     TEXT NOT NULL,
    subject    TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE (issuer, subject)
);

-- What administrators change at runtime (JSON values).
CREATE TABLE app_settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Audit trail: sign-ins, account security, administration.
CREATE TABLE audit_events (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    at         TEXT NOT NULL,
    event      TEXT NOT NULL,
    failed     INTEGER NOT NULL DEFAULT 0,
    -- Email of who acted, and who or what it was done to, at the time.
    actor      TEXT NOT NULL DEFAULT '',
    target     TEXT NOT NULL DEFAULT '',
    ip         TEXT NOT NULL DEFAULT '',
    user_agent TEXT NOT NULL DEFAULT ''
);
