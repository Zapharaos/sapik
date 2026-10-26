package trip

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/google/uuid"
)

func newTestRepository(t *testing.T) *Repository {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewRepository(db)
}

func TestArchiveAndRestore(t *testing.T) {
	ctx := context.Background()
	r := newTestRepository(t)
	tr, err := r.Create(ctx, Input{Name: "Japon", Currency: "EUR"}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if tr.ArchivedAt != "" {
		t.Fatal("a new trip is active")
	}

	archived, err := r.SetArchived(ctx, tr.ID, true)
	if err != nil || archived.ArchivedAt == "" {
		t.Fatalf("trip not archived: %+v (%v)", archived, err)
	}
	restored, err := r.SetArchived(ctx, tr.ID, false)
	if err != nil || restored.ArchivedAt != "" {
		t.Fatalf("trip not restored: %+v (%v)", restored, err)
	}
}

func TestDuplicateCopiesGroupButNotExpenses(t *testing.T) {
	ctx := context.Background()
	r := newTestRepository(t)
	tr, err := r.Create(ctx, Input{Name: "Japon", Emoji: "🗾", Currency: "EUR", AltCurrency: "JPY",
		StartDate: "2026-10-01", EndDate: "2026-10-15", Participants: []string{"Alice", "Bob"}}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`INSERT INTO expenses (id, trip_id, title, date, paid_by, currency, amount, base_amount, created_at, updated_at)
		VALUES ('e', ?, 'Ramen', '2026-10-02', ?, 'EUR', 10, 10, '', '')`, tr.ID.String(), tr.Participants[0].ID.String()); err != nil {
		t.Fatal(err)
	}

	copied, err := r.Duplicate(ctx, tr.ID, "Japon 2027", uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if copied.ID == tr.ID || copied.Name != "Japon 2027" || copied.Emoji != "🗾" || copied.AltCurrency != "JPY" {
		t.Fatalf("unexpected copy %+v", copied)
	}
	if copied.StartDate != "" || copied.ExpenseCount != 0 {
		t.Fatalf("a copy starts without dates nor expenses: %+v", copied)
	}
	if len(copied.Participants) != 2 || copied.Participants[0].Name != "Alice" || copied.Participants[0].ID == tr.Participants[0].ID {
		t.Fatalf("participants should be copied with new IDs: %+v", copied.Participants)
	}
	if len(copied.Categories) != len(tr.Categories) {
		t.Fatalf("categories should be copied: %d vs %d", len(copied.Categories), len(tr.Categories))
	}

	if _, err := r.Duplicate(ctx, tr.ID, " ", uuid.Nil); err != nil {
		t.Fatal(err)
	}
}
