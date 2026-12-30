package archive

import (
	"errors"
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// A backup made when an expense could have several categories: the first one
// stays, the others become tags of the trip, next to the backup's own tags.
func TestBuildKeepsOneCategory(t *testing.T) {
	a := Archive{
		Trip: Trip{
			Categories: []Category{{Ref: "food", Name: "Food"}, {Ref: "lyon", Name: "Lyon"}},
			Tags:       []Tag{{Ref: "t1", Name: "Friends"}, {Ref: "t2", Name: "lyon"}},
		},
		Expenses: []Expense{{Title: "Dinner", Date: "2026-10-20", PaidBy: "ana", Currency: "EUR", Amount: 30,
			Shares: []Share{{Participant: "ana", Value: 1}}, Categories: []string{"food", "lyon"}, Tags: []string{"t1"}}},
	}

	inputs := a.TagInputs()
	if len(inputs) != 2 || inputs[0].Name != "Friends" || inputs[1].Name != "lyon" {
		t.Fatalf("tags to create: %+v", inputs)
	}

	// The trip as Restore creates it.
	ana := uuid.New()
	food, lyon := trip.Category{ID: uuid.New(), Name: "Food"}, trip.Category{ID: uuid.New(), Name: "Lyon"}
	friends, lyonTag := trip.Tag{ID: uuid.New(), Name: "Friends"}, trip.Tag{ID: uuid.New(), Name: "lyon"}
	tr := trip.Trip{ID: uuid.New(), Currency: "EUR", Participants: []trip.Participant{{ID: ana, Name: "Ana"}},
		Categories: []trip.Category{food, lyon}, Tags: []trip.Tag{friends, lyonTag}}

	e, err := a.Expenses[0].Build(tr, map[string]uuid.UUID{"ana": ana}, map[string]uuid.UUID{"food": food.ID, "lyon": lyon.ID}, a.TagRefs(tr))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.CategoryIDs) != 1 || e.CategoryIDs[0] != food.ID {
		t.Fatalf("categories: %v", e.CategoryIDs)
	}
	if len(e.TagIDs) != 2 || e.TagIDs[0] != friends.ID || e.TagIDs[1] != lyonTag.ID {
		t.Fatalf("tags: %v", e.TagIDs)
	}
}

// An amount JSON could not hold once summed is left out of an import.
func TestBuildRefusesHugeAmounts(t *testing.T) {
	ana := uuid.New()
	x := Expense{Type: expense.TypeExpense, Title: "Dinner", Date: "2026-10-01", PaidBy: "a", Currency: "EUR", Amount: 1e308,
		Shares: []Share{{Participant: "a", Value: 1}}}
	_, err := x.Build(trip.Trip{Currency: "EUR"}, map[string]uuid.UUID{"a": ana}, nil, nil)
	if !errors.Is(err, money.ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
}
