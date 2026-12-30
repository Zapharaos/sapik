// Package budget keeps the budgets of a trip and compares them with what was
// spent: the group's, against the shared spending, and each participant's
// own, against what they consumed.
package budget

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// Input sets the budgets of a scope (the group, or a participant): a total
// and amounts per category, in the trip currency. Nil or zero means none.
type Input struct {
	Total      *float64              `json:"total"`
	Categories map[uuid.UUID]float64 `json:"categories"`
}

// Line is a budget and what was spent against it, in the trip currency.
// Budget is 0 when none was set (Spent is still given for the total).
type Line struct {
	CategoryID *uuid.UUID `json:"categoryId"`
	Budget     float64    `json:"budget"`
	Spent      float64    `json:"spent"`
}

// Scope is the budget of the group or of a participant.
type Scope struct {
	// Total is the total budget against all the spending; without one, it is
	// the sum of the category budgets against the spending in those categories
	// (Derived set), the rest being Elsewhere.
	Total     Line    `json:"total"`
	Derived   bool    `json:"derived"`
	Elsewhere float64 `json:"elsewhere"`
	// Categories lists the categories with a budget, in the trip's order.
	Categories []Line `json:"categories"`
}

// Report holds the group's budget and the asking participant's own (nil when
// the request is no participant).
type Report struct {
	Currency string `json:"currency"`
	Group    Scope  `json:"group"`
	Mine     *Scope `json:"mine"`
}

// Repository stores budgets.
type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// amounts maps a category (uuid.Nil for the total) to its budget.
type amounts map[uuid.UUID]float64

// load returns the budgets of a scope (uuid.Nil participant for the group).
func (r *Repository) load(ctx context.Context, tripID, participant uuid.UUID) (amounts, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT COALESCE(category_id, ''), amount FROM budgets
		WHERE trip_id = ? AND COALESCE(participant_id, '') = ?`, tripID.String(), scopeKey(participant))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a := amounts{}
	for rows.Next() {
		var category string
		var amount float64
		if err := rows.Scan(&category, &amount); err != nil {
			return nil, err
		}
		id := uuid.Nil
		if category != "" {
			id = uuid.MustParse(category)
		}
		a[id] = amount
	}
	return a, rows.Err()
}

func scopeKey(participant uuid.UUID) string {
	if participant == uuid.Nil {
		return ""
	}
	return participant.String()
}

// Set replaces the budgets of a scope (uuid.Nil participant for the group)
// and returns them as they were before and after.
func (r *Repository) Set(ctx context.Context, t trip.Trip, participant uuid.UUID, in Input) (before, after amounts, err error) {
	if in.Total != nil && *in.Total < 0 {
		return nil, nil, errors.New("budgets must be positive")
	}
	if in.Total != nil && *in.Total > money.MaxAmount {
		return nil, nil, money.ErrTooLarge
	}
	after = amounts{}
	if in.Total != nil && *in.Total > 0 {
		after[uuid.Nil] = money.Round(*in.Total, t.Currency)
	}
	known := map[uuid.UUID]bool{}
	for _, c := range t.Categories {
		known[c.ID] = true
	}
	for id, amount := range in.Categories {
		if !known[id] {
			return nil, nil, errors.New("categories must be categories of the trip")
		}
		if amount < 0 {
			return nil, nil, errors.New("budgets must be positive")
		}
		if amount > money.MaxAmount {
			return nil, nil, money.ErrTooLarge
		}
		if amount > 0 {
			after[id] = money.Round(amount, t.Currency)
		}
	}
	if before, err = r.load(ctx, t.ID, participant); err != nil {
		return nil, nil, err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM budgets WHERE trip_id = ? AND COALESCE(participant_id, '') = ?`,
		t.ID.String(), scopeKey(participant)); err != nil {
		return nil, nil, err
	}
	for category, amount := range after {
		var p, c any
		if participant != uuid.Nil {
			p = participant.String()
		}
		if category != uuid.Nil {
			c = category.String()
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO budgets (id, trip_id, participant_id, category_id, amount) VALUES (?, ?, ?, ?, ?)`,
			uuid.NewString(), t.ID.String(), p, c, amount); err != nil {
			return nil, nil, err
		}
	}
	return before, after, tx.Commit()
}

// Report compares the budgets of a trip with its expenses (every one, personal
// ones included: each scope picks its own). me is the asking participant
// (uuid.Nil for none).
func (r *Repository) Report(ctx context.Context, t trip.Trip, expenses []expense.Expense, me uuid.UUID) (Report, error) {
	group, err := r.load(ctx, t.ID, uuid.Nil)
	if err != nil {
		return Report{}, err
	}
	rep := Report{Currency: t.Currency, Group: scope(t, group, expenses, groupShare)}
	if me != uuid.Nil {
		mine, err := r.load(ctx, t.ID, me)
		if err != nil {
			return Report{}, err
		}
		s := scope(t, mine, expenses, func(e expense.Expense) float64 { return ownShare(e, me) })
		rep.Mine = &s
	}
	return rep, nil
}

// groupShare is what an expense counts in the group's spending: shared expenses only.
func groupShare(e expense.Expense) float64 {
	if e.Personal {
		return 0
	}
	return e.BaseAmount
}

// ownShare is what a participant consumed of an expense, in the trip currency.
func ownShare(e expense.Expense, p uuid.UUID) float64 {
	sum, own := 0.0, 0.0
	for _, s := range e.Shares {
		sum += s.Owed
		if s.ParticipantID == p {
			own += s.Owed
		}
	}
	if sum == 0 {
		return 0
	}
	return e.BaseAmount * own / sum
}

// scope sums the spending of a scope, in total and per category (an expense
// counts in full in its category).
func scope(t trip.Trip, budgets amounts, expenses []expense.Expense, value func(expense.Expense) float64) Scope {
	perCategory := map[uuid.UUID]float64{}
	total := 0.0
	for _, e := range expenses {
		if e.Type != expense.TypeExpense {
			continue
		}
		v := value(e)
		if v == 0 {
			continue
		}
		total += v
		for _, id := range e.CategoryIDs {
			perCategory[id] += v
		}
	}
	s := Scope{
		Total:      Line{Budget: budgets[uuid.Nil], Spent: money.Round(total, t.Currency)},
		Categories: []Line{},
	}
	for _, c := range t.Categories {
		if b, ok := budgets[c.ID]; ok {
			id := c.ID
			s.Categories = append(s.Categories, Line{CategoryID: &id, Budget: b, Spent: money.Round(perCategory[c.ID], t.Currency)})
		}
	}
	if s.Total.Budget == 0 && len(s.Categories) > 0 {
		budgeted, spent := 0.0, 0.0
		for _, l := range s.Categories {
			budgeted += l.Budget
			spent += l.Spent
		}
		s.Derived = true
		s.Elsewhere = money.Round(total-spent, t.Currency)
		s.Total.Budget, s.Total.Spent = money.Round(budgeted, t.Currency), money.Round(spent, t.Currency)
	}
	return s
}

// Describe gives budgets as displayed values ("1200.00 EUR"), by category
// name ("" for the total), for the history.
func Describe(t trip.Trip, a amounts) map[string]string {
	names := map[uuid.UUID]string{uuid.Nil: ""}
	for _, c := range t.Categories {
		names[c.ID] = c.Icon + " " + c.Name
	}
	d := map[string]string{}
	for id, amount := range a {
		d[names[id]] = fmt.Sprintf("%.*f %s", money.Decimals(t.Currency), amount, t.Currency)
	}
	return d
}
