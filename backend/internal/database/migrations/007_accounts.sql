-- Accounts. People sign up with an invitation and own the trips they create;
-- others take part in a trip as one of its participants, either with their
-- account or through a secret link sent by the owner.
CREATE TABLE users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    name          TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    admin         INTEGER NOT NULL DEFAULT 0,
    created_at    TEXT NOT NULL
);

-- Invitations to sign up, usable once. Only a hash of the token is kept.
CREATE TABLE invites (
    id         TEXT PRIMARY KEY,
    token_hash TEXT NOT NULL UNIQUE,
    note       TEXT NOT NULL DEFAULT '',
    admin      INTEGER NOT NULL DEFAULT 0,
    created_by TEXT REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    used_by    TEXT REFERENCES users (id) ON DELETE SET NULL,
    used_at    TEXT NOT NULL DEFAULT ''
);

-- Browser sessions, signed in (user_id set) or opened by participant links
-- only. Only a hash of the cookie token is kept.
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_user ON sessions (user_id);

-- Participants a session acts as, after opening their links.
CREATE TABLE session_participants (
    session_hash   TEXT NOT NULL REFERENCES sessions (token_hash) ON DELETE CASCADE,
    participant_id TEXT NOT NULL REFERENCES participants (id) ON DELETE CASCADE,
    PRIMARY KEY (session_hash, participant_id)
);
CREATE INDEX idx_session_participants_participant ON session_participants (participant_id);

-- Trips created before accounts are given to the first administrator.
ALTER TABLE trips ADD COLUMN owner_id TEXT REFERENCES users (id);
CREATE INDEX idx_trips_owner ON trips (owner_id);

-- The account a participant is, and the hash of their secret link.
ALTER TABLE participants ADD COLUMN user_id TEXT REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE participants ADD COLUMN link_hash TEXT;
CREATE INDEX idx_participants_user ON participants (user_id);
CREATE UNIQUE INDEX idx_participants_link ON participants (link_hash) WHERE link_hash IS NOT NULL;

-- Who added a custom brand (empty for brands added before accounts).
ALTER TABLE brands ADD COLUMN created_by TEXT NOT NULL DEFAULT '';
