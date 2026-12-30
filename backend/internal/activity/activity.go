// Package activity records the history of a trip: who created, changed or
// deleted what, and when.
package activity

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// Action is what happened.
type Action string

const (
	ExpenseCreated     Action = "expense.created"
	ExpenseUpdated     Action = "expense.updated"
	ExpenseDeleted     Action = "expense.deleted"
	AttachmentAdded    Action = "attachment.added"
	AttachmentRemoved  Action = "attachment.removed"
	TripCreated        Action = "trip.created"
	TripUpdated        Action = "trip.updated"
	TripArchived       Action = "trip.archived"
	TripRestored       Action = "trip.restored"
	ParticipantAdded   Action = "participant.added"
	ParticipantUpdated Action = "participant.updated"
	ParticipantRemoved Action = "participant.removed"
	// ParticipantLinked: an account became the participant; ParticipantJoined:
	// someone opened the participant's link.
	ParticipantLinked   Action = "participant.linked"
	ParticipantUnlinked Action = "participant.unlinked"
	ParticipantJoined   Action = "participant.joined"
	LinkCreated         Action = "link.created"
	LinkRevoked         Action = "link.revoked"
	CategoryAdded       Action = "category.added"
	CategoryUpdated     Action = "category.updated"
	CategoryRemoved     Action = "category.removed"
	TagAdded            Action = "tag.added"
	TagUpdated          Action = "tag.updated"
	TagRemoved          Action = "tag.removed"
	BudgetUpdated       Action = "budget.updated"
)

// Change is a field and its values before and after, as displayed (amounts
// with their currency, participant and category names...). From is empty for
// a creation, To for a deletion.
type Change struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// Entry is one line of the history.
type Entry struct {
	ID        uuid.UUID  `json:"id"`
	TripID    uuid.UUID  `json:"tripId"`
	At        time.Time  `json:"at"`
	ActorUser *uuid.UUID `json:"-"`
	ActorName string     `json:"actorName"`
	Action    Action     `json:"action"`
	ExpenseID *uuid.UUID `json:"expenseId"`
	Subject   string     `json:"subject"`
	Changes   []Change   `json:"changes"`
	// Who may see an entry about an expense: the participants it involves
	// (personal ones only by their payer).
	Involved []uuid.UUID `json:"-"`
	Personal bool        `json:"-"`
}

// Repository stores the history.
type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Record adds an entry, dated now.
func (r *Repository) Record(ctx context.Context, e Entry) error {
	if e.Changes == nil {
		e.Changes = []Change{}
	}
	if e.Involved == nil {
		e.Involved = []uuid.UUID{}
	}
	changes, _ := json.Marshal(e.Changes)
	involved, _ := json.Marshal(e.Involved)
	var actor, expenseID any
	if e.ActorUser != nil {
		actor = e.ActorUser.String()
	}
	if e.ExpenseID != nil {
		expenseID = e.ExpenseID.String()
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO activities (id, trip_id, at, actor_user, actor_name, action, expense_id, involved, personal, subject, changes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), e.TripID.String(), time.Now().UTC().Format(time.RFC3339Nano), actor, e.ActorName, e.Action,
		expenseID, string(involved), e.Personal, e.Subject, string(changes))
	return err
}

// Filter narrows a listing.
type Filter struct {
	// Viewer only sees entries about the expenses they are part of; with
	// uuid.Nil, about every shared one (like expense.Visibility).
	Viewer uuid.UUID
	// Expense limits the listing to one expense (uuid.Nil for all).
	Expense uuid.UUID
	// Before lists entries older than this one (zero for the latest).
	Before time.Time
	Limit  int
}

// List returns the entries of a trip visible with the filter, most recent first.
func (r *Repository) List(ctx context.Context, tripID uuid.UUID, f Filter) ([]Entry, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	query := `SELECT id, at, actor_user, actor_name, action, expense_id, subject, changes FROM activities WHERE trip_id = ?`
	args := []any{tripID.String()}
	if f.Viewer == uuid.Nil {
		query += ` AND personal = 0`
	} else {
		query += ` AND (expense_id IS NULL OR EXISTS (SELECT 1 FROM json_each(involved) WHERE value = ?))`
		args = append(args, f.Viewer.String())
	}
	if f.Expense != uuid.Nil {
		query += ` AND expense_id = ?`
		args = append(args, f.Expense.String())
	}
	if !f.Before.IsZero() {
		query += ` AND at < ?`
		args = append(args, f.Before.UTC().Format(time.RFC3339Nano))
	}
	query += ` ORDER BY at DESC LIMIT ?`
	args = append(args, f.Limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Entry{}
	for rows.Next() {
		var e Entry
		var id, at, changes string
		var actor, expenseID sql.NullString
		if err := rows.Scan(&id, &at, &actor, &e.ActorName, &e.Action, &expenseID, &e.Subject, &changes); err != nil {
			return nil, err
		}
		e.ID, e.TripID = uuid.MustParse(id), tripID
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		if expenseID.Valid {
			x := uuid.MustParse(expenseID.String)
			e.ExpenseID = &x
		}
		if err := json.Unmarshal([]byte(changes), &e.Changes); err != nil || e.Changes == nil {
			e.Changes = []Change{}
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// ForExpense describes an action on an expense, from its state before (nil
// for a creation) and after (nil for a deletion). Names are taken from the trip.
func ForExpense(action Action, before, after *expense.Expense, t trip.Trip) Entry {
	current := after
	if current == nil {
		current = before
	}
	e := Entry{TripID: t.ID, Action: action, Subject: current.Title, Personal: true}
	id := current.ID
	e.ExpenseID = &id

	// Seen by whoever is part of it, before or after the change.
	seen := map[uuid.UUID]bool{}
	for _, x := range []*expense.Expense{before, after} {
		if x == nil {
			continue
		}
		e.Personal = e.Personal && x.Personal
		for _, p := range append([]uuid.UUID{x.PaidBy}, shareIDs(x)...) {
			if !seen[p] {
				seen[p] = true
				e.Involved = append(e.Involved, p)
			}
		}
	}

	from, to := describe(before, t), describe(after, t)
	for _, field := range expenseFields {
		if from[field] != to[field] {
			e.Changes = append(e.Changes, Change{Field: field, From: from[field], To: to[field]})
		}
	}
	return e
}

// expenseFields are the fields of an expense shown in the history, in order.
var expenseFields = []string{"title", "type", "amount", "altAmount", "date", "paidBy", "split", "categories", "tags", "paymentMethod", "brand", "notes"}

// describe gives the displayed value of each field of an expense (none for nil).
func describe(x *expense.Expense, t trip.Trip) map[string]string {
	d := map[string]string{}
	if x == nil {
		return d
	}
	names := map[uuid.UUID]string{}
	for _, p := range t.Participants {
		names[p.ID] = p.Name
	}
	categories := map[uuid.UUID]string{}
	for _, c := range t.Categories {
		categories[c.ID] = strings.TrimSpace(c.Icon + " " + c.Name)
	}

	d["title"] = x.Title
	d["type"] = string(x.Type)
	d["amount"] = Amount(x.Amount, x.Currency)
	if x.AltCurrency != "" {
		d["altAmount"] = Amount(x.AltAmount, x.AltCurrency)
	}
	d["date"] = x.Date
	d["paidBy"] = names[x.PaidBy]
	parts := []string{}
	for _, s := range x.Shares {
		part := names[s.ParticipantID]
		if x.SplitMode != expense.SplitEqual && x.Type == expense.TypeExpense {
			part += " " + Amount(s.Owed, x.Currency)
		}
		parts = append(parts, part)
	}
	d["split"] = strings.Join(parts, ", ")
	cats := []string{}
	for _, id := range x.CategoryIDs {
		cats = append(cats, categories[id])
	}
	sort.Strings(cats)
	d["categories"] = strings.Join(cats, ", ")
	tagNames := map[uuid.UUID]string{}
	for _, tag := range t.Tags {
		tagNames[tag.ID] = strings.TrimSpace(tag.Icon + " " + tag.Name)
	}
	tags := []string{}
	for _, id := range x.TagIDs {
		tags = append(tags, tagNames[id])
	}
	sort.Strings(tags)
	d["tags"] = strings.Join(tags, ", ")
	d["paymentMethod"] = string(x.PaymentMethod)
	d["brand"] = x.Brand
	d["notes"] = x.Notes
	return d
}

func shareIDs(x *expense.Expense) []uuid.UUID {
	ids := make([]uuid.UUID, len(x.Shares))
	for i, s := range x.Shares {
		ids[i] = s.ParticipantID
	}
	return ids
}

// Amount formats an amount with its currency ("12.50 EUR").
func Amount(v float64, currency string) string {
	return strconv.FormatFloat(money.Round(v, currency), 'f', money.Decimals(currency), 64) + " " + currency
}

// TripChanges lists the settings of a trip that changed.
func TripChanges(before, after trip.Trip) []Change {
	changes := []Change{}
	add := func(field, from, to string) {
		if from != to {
			changes = append(changes, Change{Field: field, From: from, To: to})
		}
	}
	add("name", before.Name, after.Name)
	add("emoji", before.Emoji, after.Emoji)
	add("description", before.Description, after.Description)
	add("currency", before.Currency, after.Currency)
	add("altCurrency", before.AltCurrency, after.AltCurrency)
	add("startDate", before.StartDate, after.StartDate)
	add("endDate", before.EndDate, after.EndDate)
	return changes
}
