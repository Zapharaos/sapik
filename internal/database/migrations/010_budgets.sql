-- Budgets of a trip: the group's (participant_id empty), set by the owner,
-- and each participant's own, private. category_id empty is the total.
CREATE TABLE budgets (
    id             TEXT PRIMARY KEY,
    trip_id        TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    participant_id TEXT REFERENCES participants (id) ON DELETE CASCADE,
    category_id    TEXT REFERENCES categories (id) ON DELETE CASCADE,
    amount         REAL NOT NULL
);
CREATE UNIQUE INDEX idx_budgets_line ON budgets (trip_id, COALESCE(participant_id, ''), COALESCE(category_id, ''));
