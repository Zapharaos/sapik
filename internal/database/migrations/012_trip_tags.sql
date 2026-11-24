-- Tags are declared in the trip, like categories, and an expense picks
-- several of them. The free words of 011 become the tags of their trip (one
-- per name, ignoring case).
CREATE TABLE tags (
    id       TEXT PRIMARY KEY,
    trip_id  TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    position INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_tags_trip ON tags (trip_id);
CREATE UNIQUE INDEX idx_tags_name ON tags (trip_id, name COLLATE NOCASE);

CREATE TABLE expense_tags (
    expense_id TEXT NOT NULL REFERENCES expenses (id) ON DELETE CASCADE,
    tag_id     TEXT NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (expense_id, tag_id)
);
CREATE INDEX idx_expense_tags_tag ON expense_tags (tag_id);

INSERT INTO tags (id, trip_id, name, position)
SELECT lower(substr(h, 1, 8) || '-' || substr(h, 9, 4) || '-4' || substr(h, 14, 3) || '-' ||
             substr('89ab', 1 + abs(random()) % 4, 1) || substr(h, 18, 3) || '-' || substr(h, 21, 12)),
       trip_id, name, position
FROM (
    SELECT hex(randomblob(16)) AS h, trip_id, name,
           ROW_NUMBER() OVER (PARTITION BY trip_id ORDER BY lower(name)) - 1 AS position
    FROM (
        SELECT e.trip_id, MIN(j.value) AS name
        FROM expenses e, json_each(e.tags) j
        WHERE trim(j.value) != ''
        GROUP BY e.trip_id, lower(j.value)
    )
);

INSERT OR IGNORE INTO expense_tags (expense_id, tag_id)
SELECT e.id, t.id
FROM expenses e, json_each(e.tags) j
JOIN tags t ON t.trip_id = e.trip_id AND t.name = j.value COLLATE NOCASE;

ALTER TABLE expenses DROP COLUMN tags;
