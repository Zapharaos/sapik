package database

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// An expense with several categories keeps the first one (in the trip's
// order); the others become tags of the trip, which the expense has.
func TestTagsMigration(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(t.TempDir(), "old.db"))+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// The database as it was before the tags.
	if _, err := db.Exec(`CREATE TABLE schema_migrations (name TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	entries, _ := migrations.ReadDir("migrations")
	for _, e := range entries {
		if e.Name() >= "011" {
			break
		}
		content, _ := migrations.ReadFile("migrations/" + e.Name())
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations (name) VALUES (?)`, e.Name()); err != nil {
			t.Fatal(err)
		}
	}

	for _, q := range []string{
		`INSERT INTO trips (id, name, currency, created_at, updated_at) VALUES ('t', 'Road trip', 'EUR', '', '')`,
		`INSERT INTO participants (id, trip_id, name, created_at) VALUES ('p', 't', 'Ana', '')`,
		`INSERT INTO categories (id, trip_id, name, position) VALUES ('food', 't', 'Food', 0), ('lyon', 't', 'Lyon', 5), ('hotel', 't', 'Hotel', 2)`,
		`INSERT INTO expenses (id, trip_id, title, date, paid_by, currency, amount, base_amount, created_at, updated_at)
			VALUES ('many', 't', 'Dinner', '2026-10-20', 'p', 'EUR', 30, 30, '', ''), ('one', 't', 'Room', '2026-10-20', 'p', 'EUR', 80, 80, '', '')`,
		`INSERT INTO expense_categories (expense_id, category_id) VALUES ('many', 'lyon'), ('many', 'food'), ('many', 'hotel'), ('one', 'hotel')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := migrate(db); err != nil {
		t.Fatal(err)
	}

	check := func(expense, category, tags string) {
		t.Helper()
		var gotCategory, gotTags string
		if err := db.QueryRow(`SELECT ec.category_id, COALESCE((SELECT group_concat(name, ',') FROM (
				SELECT tg.name FROM expense_tags et JOIN tags tg ON tg.id = et.tag_id WHERE et.expense_id = e.id ORDER BY tg.position)), '')
			FROM expenses e JOIN expense_categories ec ON ec.expense_id = e.id WHERE e.id = ?`, expense).
			Scan(&gotCategory, &gotTags); err != nil {
			t.Fatal(err)
		}
		if gotCategory != category || gotTags != tags {
			t.Fatalf("%s: category %s, tags %s; expected %s, %s", expense, gotCategory, gotTags, category, tags)
		}
	}
	// The extra categories became tags of the trip, sorted by name.
	check("many", "food", "Hotel,Lyon")
	check("one", "hotel", "")
	var id string
	if err := db.QueryRow(`SELECT id FROM tags WHERE name = 'Lyon'`).Scan(&id); err != nil || len(id) != 36 || id[14] != '4' {
		t.Fatalf("tag id %q: %v", id, err)
	}

	if _, err := db.Exec(`INSERT INTO expense_categories (expense_id, category_id) VALUES ('one', 'food')`); err == nil {
		t.Fatal("a second category was accepted")
	}
}
