-- Links to choose a new password, made by an administrator for an account
-- (or from the command line). Only a hash of the token is kept; a link
-- works once, and a new one replaces the previous ones.
CREATE TABLE password_resets (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);
CREATE INDEX idx_password_resets_user ON password_resets (user_id);
