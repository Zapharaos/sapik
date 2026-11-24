-- Tags get an icon and a color, like categories (empty: the app's default).
ALTER TABLE tags ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE tags ADD COLUMN color TEXT NOT NULL DEFAULT '';
