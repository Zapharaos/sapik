-- History of a trip: what changed, when, and who did it.
CREATE TABLE activities (
    id         TEXT PRIMARY KEY,
    trip_id    TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    at         TEXT NOT NULL,
    -- The account, or the participant of a link, who acted; actor_name is
    -- their name at the time.
    actor_user TEXT REFERENCES users (id) ON DELETE SET NULL,
    actor_name TEXT NOT NULL,
    action     TEXT NOT NULL,
    -- The expense concerned (kept after it is deleted, hence no reference),
    -- the participants it involves and whether it is personal: who may see
    -- the entry follows who may see the expense.
    expense_id TEXT,
    involved   TEXT NOT NULL DEFAULT '[]',
    personal   INTEGER NOT NULL DEFAULT 0,
    -- What the entry is about (an expense title, a participant name...).
    subject    TEXT NOT NULL DEFAULT '',
    -- The changed fields, as JSON [{"field", "from", "to"}].
    changes    TEXT NOT NULL DEFAULT '[]'
);
CREATE INDEX idx_activities_trip ON activities (trip_id, at);
CREATE INDEX idx_activities_expense ON activities (expense_id);
