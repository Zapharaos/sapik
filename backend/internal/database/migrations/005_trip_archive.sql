-- When a trip was archived (empty while it is active). Archived trips are
-- listed apart and kept as they are.
ALTER TABLE trips ADD COLUMN archived_at TEXT NOT NULL DEFAULT '';
