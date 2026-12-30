package expense

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

func TestListHidesOthersPersonalExpenses(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	tr, err := trip.NewRepository(db).Create(ctx, trip.Input{Name: "Test", Currency: "EUR", Participants: []string{"A", "B", "C"}}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := tr.Participants[0].ID, tr.Participants[1].ID, tr.Participants[2].ID
	repo := NewRepository(db)

	save := func(title string, paidBy uuid.UUID, shares ...ShareInput) {
		e, err := Build(ctx, Input{Title: title, Date: "2026-10-20", PaidBy: paidBy, Amount: ptr(10), Shares: shares}, tr, fixedRates{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Save(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	save("Dinner", a, ShareInput{a, 1}, ShareInput{b, 1})
	save("A's souvenir", a, ShareInput{a, 1})
	save("B's souvenir", b, ShareInput{b, 1})

	titles := func(v Visibility) map[string]int {
		list, err := repo.List(ctx, tr.ID, v)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, e := range list {
			got[e.Title] = len(e.Shares)
		}
		return got
	}

	if got := titles(Visibility{Viewer: a}); len(got) != 2 || got["Dinner"] != 2 || got["A's souvenir"] != 1 {
		t.Fatalf("A should see the dinner and their own souvenir, with their shares: %v", got)
	}
	if got := titles(Visibility{Viewer: c}); len(got) != 0 {
		t.Fatalf("C is in none of the expenses: %v", got)
	}
	if got := titles(Shared); len(got) != 1 || got["Dinner"] != 2 {
		t.Fatalf("shared listing should only hold the dinner: %v", got)
	}
	if got := titles(Visibility{All: true}); len(got) != 3 {
		t.Fatalf("internal listing should hold everything: %v", got)
	}

	e, err := Build(ctx, Input{Title: "Cab", Date: "2026-10-21", PaidBy: a, Amount: ptr(8), PaymentMethod: PaymentCash,
		Shares: []ShareInput{{a, 1}, {b, 1}}}, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if e, err = repo.Save(ctx, e); err != nil || e.PaymentMethod != PaymentCash {
		t.Fatalf("payment method not saved: %q (%v)", e.PaymentMethod, err)
	}

	tr, err = trip.NewRepository(db).Get(ctx, tr.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tr.ExpenseCount != 2 || tr.Total != 18 {
		t.Fatalf("trip summary should only count shared expenses: %d expenses, total %v", tr.ExpenseCount, tr.Total)
	}
}

func TestAttachmentKind(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	tr, err := trip.NewRepository(db).Create(ctx, trip.Input{Name: "Test", Currency: "EUR", Participants: []string{"A"}}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	a := tr.Participants[0].ID
	repo := NewRepository(db)
	e, err := Build(ctx, Input{Title: "Train", Date: "2026-10-20", PaidBy: a, Amount: ptr(30), Shares: []ShareInput{{a, 1}}}, tr, fixedRates{})
	if err != nil {
		t.Fatal(err)
	}
	if e, err = repo.Save(ctx, e); err != nil {
		t.Fatal(err)
	}

	img, err := repo.AddImage(ctx, Image{ID: uuid.New(), ExpenseID: e.ID, Filename: "billet.pdf", ContentType: "application/pdf", Size: 10, Kind: AttachmentTicket})
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetImage(ctx, img.ID)
	if err != nil || got.Kind != AttachmentTicket || got.ContentType != "application/pdf" {
		t.Fatalf("attachment not stored as a ticket: %+v (%v)", got, err)
	}

	if got, err = repo.SetImageKind(ctx, img.ID, AttachmentReceipt); err != nil || got.Kind != AttachmentReceipt {
		t.Fatalf("label not changed: %+v (%v)", got, err)
	}
	if _, err := repo.SetImageKind(ctx, uuid.New(), AttachmentPhoto); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	if ValidAttachmentKind("invoice") || !ValidAttachmentKind(AttachmentNone) {
		t.Fatal("unexpected label validation")
	}
}
