-- Brands added by users, with an uploaded logo (built-in brands live in the code).
CREATE TABLE brands (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    aliases      TEXT NOT NULL DEFAULT '[]',
    content_type TEXT NOT NULL,
    created_at   TEXT NOT NULL
);

-- Brand of an expense: a built-in key ("airbnb") or "c-<id>" for a custom one.
ALTER TABLE expenses ADD COLUMN brand TEXT NOT NULL DEFAULT '';
