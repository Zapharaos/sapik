CREATE TABLE trips (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    emoji        TEXT NOT NULL DEFAULT '',
    currency     TEXT NOT NULL,
    alt_currency TEXT NOT NULL DEFAULT '',
    start_date   TEXT NOT NULL DEFAULT '',
    end_date     TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE participants (
    id         TEXT PRIMARY KEY,
    trip_id    TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    color      TEXT NOT NULL DEFAULT '',
    position   INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_participants_trip ON participants (trip_id);

CREATE TABLE categories (
    id       TEXT PRIMARY KEY,
    trip_id  TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    name     TEXT NOT NULL,
    icon     TEXT NOT NULL DEFAULT '',
    color    TEXT NOT NULL DEFAULT '',
    position INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_categories_trip ON categories (trip_id);

CREATE TABLE expenses (
    id           TEXT PRIMARY KEY,
    trip_id      TEXT NOT NULL REFERENCES trips (id) ON DELETE CASCADE,
    type         TEXT NOT NULL DEFAULT 'expense',
    title        TEXT NOT NULL,
    notes        TEXT NOT NULL DEFAULT '',
    date         TEXT NOT NULL,
    paid_by      TEXT NOT NULL REFERENCES participants (id),
    currency     TEXT NOT NULL,
    amount       REAL NOT NULL,
    alt_currency TEXT NOT NULL DEFAULT '',
    alt_amount   REAL NOT NULL DEFAULT 0,
    rate         REAL NOT NULL DEFAULT 0,
    rate_source  TEXT NOT NULL DEFAULT '',
    rate_date    TEXT NOT NULL DEFAULT '',
    base_amount  REAL NOT NULL,
    base_rate    REAL NOT NULL DEFAULT 1,
    split_mode   TEXT NOT NULL DEFAULT 'equal',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);
CREATE INDEX idx_expenses_trip_date ON expenses (trip_id, date);

CREATE TABLE expense_shares (
    expense_id     TEXT NOT NULL REFERENCES expenses (id) ON DELETE CASCADE,
    participant_id TEXT NOT NULL REFERENCES participants (id),
    value          REAL NOT NULL,
    owed           REAL NOT NULL,
    PRIMARY KEY (expense_id, participant_id)
);
CREATE INDEX idx_expense_shares_participant ON expense_shares (participant_id);

CREATE TABLE expense_categories (
    expense_id  TEXT NOT NULL REFERENCES expenses (id) ON DELETE CASCADE,
    category_id TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    PRIMARY KEY (expense_id, category_id)
);

CREATE TABLE expense_images (
    id           TEXT PRIMARY KEY,
    expense_id   TEXT NOT NULL REFERENCES expenses (id) ON DELETE CASCADE,
    filename     TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size         INTEGER NOT NULL,
    created_at   TEXT NOT NULL
);
CREATE INDEX idx_expense_images_expense ON expense_images (expense_id);

-- Exchange rate cache. period is "YYYY-MM-DD" for daily rates or
-- "YYYY-MM-DDTHH" for live rates bucketed per hour.
CREATE TABLE rates (
    base       TEXT NOT NULL,
    quote      TEXT NOT NULL,
    period     TEXT NOT NULL,
    source     TEXT NOT NULL,
    rate       REAL NOT NULL,
    rate_date  TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (base, quote, period)
);
