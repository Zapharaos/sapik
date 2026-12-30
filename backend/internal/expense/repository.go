package expense

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/google/uuid"
)

// Repository persists expenses, their shares, categories and images.
type Repository struct {
	db *sql.DB
}

// NewRepository creates an expense repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const expenseColumns = `id, trip_id, type, title, notes, brand, date, paid_by, payment_method, currency, amount, alt_currency, alt_amount,
	rate, rate_source, rate_date, base_amount, base_rate, split_mode, personal, created_at, updated_at`

type scanner interface {
	Scan(dest ...any) error
}

func scanExpense(row scanner) (Expense, error) {
	var e Expense
	var id, tripID, paidBy, rateSource, createdAt, updatedAt string
	err := row.Scan(&id, &tripID, &e.Type, &e.Title, &e.Notes, &e.Brand, &e.Date, &paidBy, &e.PaymentMethod, &e.Currency, &e.Amount, &e.AltCurrency, &e.AltAmount,
		&e.Rate, &rateSource, &e.RateDate, &e.BaseAmount, &e.BaseRate, &e.SplitMode, &e.Personal, &createdAt, &updatedAt)
	if err != nil {
		return Expense{}, err
	}
	e.ID = uuid.MustParse(id)
	e.TripID = uuid.MustParse(tripID)
	e.PaidBy = uuid.MustParse(paidBy)
	e.RateSource = rates.Source(rateSource)
	e.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	e.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	e.Shares = []Share{}
	e.CategoryIDs = []uuid.UUID{}
	e.TagIDs = []uuid.UUID{}
	e.Images = []Image{}
	return e, nil
}

// Visibility tells which expenses a listing includes.
type Visibility struct {
	// All includes every expense (internal use: recomputing a trip).
	All bool
	// Viewer limits the listing to the expenses this participant paid or
	// shares, their personal ones included. With uuid.Nil, every expense
	// shared by the group is listed and no personal one.
	Viewer uuid.UUID
}

// Shared lists the expenses shared by the group, without any personal one.
var Shared = Visibility{}

// Visible reports whether an expense is visible with this visibility.
func (v Visibility) Visible(e Expense) bool {
	switch {
	case v.All:
		return true
	case v.Viewer == uuid.Nil:
		return !e.Personal
	}
	return e.Involves(v.Viewer)
}

// Involves reports whether a participant paid the expense or has a share of it.
func (e Expense) Involves(participant uuid.UUID) bool {
	if e.PaidBy == participant {
		return true
	}
	for _, s := range e.Shares {
		if s.ParticipantID == participant {
			return true
		}
	}
	return false
}

// List returns the expenses of a trip visible with the given visibility, most recent first.
func (r *Repository) List(ctx context.Context, tripID uuid.UUID, visibility Visibility) ([]Expense, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+expenseColumns+` FROM expenses WHERE trip_id = ?
		AND (personal = 0 OR ? OR paid_by = ?)
		ORDER BY datetime(date) DESC, created_at DESC`, tripID.String(), visibility.All, visibility.Viewer.String())
	if err != nil {
		return nil, err
	}
	list := []Expense{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		index[e.ID] = len(list)
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return list, nil
	}

	// Children are loaded per trip in three queries rather than per expense.
	if err := r.eachRow(ctx, `SELECT s.expense_id, s.participant_id, s.value, s.owed FROM expense_shares s
		JOIN expenses e ON e.id = s.expense_id JOIN participants p ON p.id = s.participant_id
		WHERE e.trip_id = ? ORDER BY p.position`, tripID, func(row scanner) error {
		var expenseID, participantID string
		var s Share
		if err := row.Scan(&expenseID, &participantID, &s.Value, &s.Owed); err != nil {
			return err
		}
		s.ParticipantID = uuid.MustParse(participantID)
		i, ok := index[uuid.MustParse(expenseID)]
		if !ok {
			return nil
		}
		list[i].Shares = append(list[i].Shares, s)
		return nil
	}); err != nil {
		return nil, err
	}

	if err := r.eachRow(ctx, `SELECT ec.expense_id, ec.category_id FROM expense_categories ec
		JOIN expenses e ON e.id = ec.expense_id JOIN categories c ON c.id = ec.category_id
		WHERE e.trip_id = ? ORDER BY c.position`, tripID, func(row scanner) error {
		var expenseID, categoryID string
		if err := row.Scan(&expenseID, &categoryID); err != nil {
			return err
		}
		i, ok := index[uuid.MustParse(expenseID)]
		if !ok {
			return nil
		}
		list[i].CategoryIDs = append(list[i].CategoryIDs, uuid.MustParse(categoryID))
		return nil
	}); err != nil {
		return nil, err
	}

	if err := r.eachRow(ctx, `SELECT et.expense_id, et.tag_id FROM expense_tags et
		JOIN expenses e ON e.id = et.expense_id JOIN tags t ON t.id = et.tag_id
		WHERE e.trip_id = ? ORDER BY t.position, t.name`, tripID, func(row scanner) error {
		var expenseID, tagID string
		if err := row.Scan(&expenseID, &tagID); err != nil {
			return err
		}
		i, ok := index[uuid.MustParse(expenseID)]
		if !ok {
			return nil
		}
		list[i].TagIDs = append(list[i].TagIDs, uuid.MustParse(tagID))
		return nil
	}); err != nil {
		return nil, err
	}

	if err := r.eachRow(ctx, `SELECT i.id, i.expense_id, i.filename, i.content_type, i.size, i.kind, i.created_at FROM expense_images i
		JOIN expenses e ON e.id = i.expense_id WHERE e.trip_id = ? ORDER BY i.created_at`, tripID, func(row scanner) error {
		img, err := scanImage(row)
		if err != nil {
			return err
		}
		i, ok := index[img.ExpenseID]
		if !ok {
			return nil
		}
		list[i].Images = append(list[i].Images, img)
		return nil
	}); err != nil {
		return nil, err
	}

	// Who is involved is only known once the shares are loaded.
	visible := list[:0]
	for _, e := range list {
		if visibility.Visible(e) {
			visible = append(visible, e)
		}
	}
	return visible, nil
}

func (r *Repository) eachRow(ctx context.Context, query string, tripID uuid.UUID, fn func(scanner) error) error {
	rows, err := r.db.QueryContext(ctx, query, tripID.String())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Get returns an expense of a trip.
func (r *Repository) Get(ctx context.Context, tripID, id uuid.UUID) (Expense, error) {
	e, err := scanExpense(r.db.QueryRowContext(ctx, `SELECT `+expenseColumns+` FROM expenses WHERE id = ? AND trip_id = ?`, id.String(), tripID.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return Expense{}, ErrNotFound
	}
	if err != nil {
		return Expense{}, err
	}

	rows, err := r.db.QueryContext(ctx, `SELECT s.participant_id, s.value, s.owed FROM expense_shares s
		JOIN participants p ON p.id = s.participant_id WHERE s.expense_id = ? ORDER BY p.position`, id.String())
	if err != nil {
		return Expense{}, err
	}
	for rows.Next() {
		var participantID string
		var s Share
		if err := rows.Scan(&participantID, &s.Value, &s.Owed); err != nil {
			rows.Close()
			return Expense{}, err
		}
		s.ParticipantID = uuid.MustParse(participantID)
		e.Shares = append(e.Shares, s)
	}
	rows.Close()

	rows, err = r.db.QueryContext(ctx, `SELECT ec.category_id FROM expense_categories ec
		JOIN categories c ON c.id = ec.category_id WHERE ec.expense_id = ? ORDER BY c.position`, id.String())
	if err != nil {
		return Expense{}, err
	}
	for rows.Next() {
		var categoryID string
		if err := rows.Scan(&categoryID); err != nil {
			rows.Close()
			return Expense{}, err
		}
		e.CategoryIDs = append(e.CategoryIDs, uuid.MustParse(categoryID))
	}
	rows.Close()

	rows, err = r.db.QueryContext(ctx, `SELECT et.tag_id FROM expense_tags et
		JOIN tags t ON t.id = et.tag_id WHERE et.expense_id = ? ORDER BY t.position, t.name`, id.String())
	if err != nil {
		return Expense{}, err
	}
	for rows.Next() {
		var tagID string
		if err := rows.Scan(&tagID); err != nil {
			rows.Close()
			return Expense{}, err
		}
		e.TagIDs = append(e.TagIDs, uuid.MustParse(tagID))
	}
	rows.Close()

	e.Images, err = r.Images(ctx, id)
	if err != nil {
		return Expense{}, err
	}
	return e, nil
}

// Save inserts the expense when its ID is nil, or replaces it otherwise.
func (r *Repository) Save(ctx context.Context, e Expense) (Expense, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Expense{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if e.ID, err = SaveTx(ctx, tx, e); err != nil {
		return Expense{}, err
	}
	if err := tx.Commit(); err != nil {
		return Expense{}, err
	}
	return r.Get(ctx, e.TripID, e.ID)
}

// SaveTx is Save within a transaction; it returns the ID of the expense.
func SaveTx(ctx context.Context, tx *sql.Tx, e Expense) (uuid.UUID, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var err error
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO expenses (`+expenseColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID.String(), e.TripID.String(), e.Type, e.Title, e.Notes, e.Brand, e.Date, e.PaidBy.String(), e.PaymentMethod, e.Currency, e.Amount, e.AltCurrency, e.AltAmount,
			e.Rate, string(e.RateSource), e.RateDate, e.BaseAmount, e.BaseRate, e.SplitMode, e.Personal, now, now)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, `UPDATE expenses SET type = ?, title = ?, notes = ?, brand = ?, date = ?, paid_by = ?, payment_method = ?, currency = ?, amount = ?,
			alt_currency = ?, alt_amount = ?, rate = ?, rate_source = ?, rate_date = ?, base_amount = ?, base_rate = ?, split_mode = ?, personal = ?, updated_at = ?
			WHERE id = ? AND trip_id = ?`,
			e.Type, e.Title, e.Notes, e.Brand, e.Date, e.PaidBy.String(), e.PaymentMethod, e.Currency, e.Amount, e.AltCurrency, e.AltAmount,
			e.Rate, string(e.RateSource), e.RateDate, e.BaseAmount, e.BaseRate, e.SplitMode, e.Personal, now, e.ID.String(), e.TripID.String())
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return uuid.Nil, ErrNotFound
			}
		}
	}
	if err != nil {
		return uuid.Nil, err
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM expense_shares WHERE expense_id = ?`, e.ID.String()); err != nil {
		return uuid.Nil, err
	}
	for _, s := range e.Shares {
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_shares (expense_id, participant_id, value, owed) VALUES (?, ?, ?, ?)`,
			e.ID.String(), s.ParticipantID.String(), s.Value, s.Owed); err != nil {
			return uuid.Nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM expense_categories WHERE expense_id = ?`, e.ID.String()); err != nil {
		return uuid.Nil, err
	}
	for _, id := range e.CategoryIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_categories (expense_id, category_id) VALUES (?, ?)`, e.ID.String(), id.String()); err != nil {
			return uuid.Nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM expense_tags WHERE expense_id = ?`, e.ID.String()); err != nil {
		return uuid.Nil, err
	}
	for _, id := range e.TagIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO expense_tags (expense_id, tag_id) VALUES (?, ?)`, e.ID.String(), id.String()); err != nil {
			return uuid.Nil, err
		}
	}

	return e.ID, nil
}

// Delete removes an expense. Its image rows go with it; files are the caller's concern.
func (r *Repository) Delete(ctx context.Context, tripID, id uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM expenses WHERE id = ? AND trip_id = ?`, id.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanImage(row scanner) (Image, error) {
	var img Image
	var id, expenseID, createdAt string
	if err := row.Scan(&id, &expenseID, &img.Filename, &img.ContentType, &img.Size, &img.Kind, &createdAt); err != nil {
		return Image{}, err
	}
	img.ID = uuid.MustParse(id)
	img.ExpenseID = uuid.MustParse(expenseID)
	img.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	return img, nil
}

// Images returns the images of an expense.
func (r *Repository) Images(ctx context.Context, expenseID uuid.UUID) ([]Image, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, expense_id, filename, content_type, size, kind, created_at FROM expense_images
		WHERE expense_id = ? ORDER BY created_at`, expenseID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Image{}
	for rows.Next() {
		img, err := scanImage(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, img)
	}
	return list, rows.Err()
}

// TripImageIDs returns the IDs of every image of a trip (to remove their files).
func (r *Repository) TripImageIDs(ctx context.Context, tripID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT i.id FROM expense_images i JOIN expenses e ON e.id = i.expense_id WHERE e.trip_id = ?`, tripID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []uuid.UUID{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, uuid.MustParse(id))
	}
	return ids, rows.Err()
}

// GetImage returns an image by ID.
func (r *Repository) GetImage(ctx context.Context, id uuid.UUID) (Image, error) {
	img, err := scanImage(r.db.QueryRowContext(ctx, `SELECT id, expense_id, filename, content_type, size, kind, created_at FROM expense_images WHERE id = ?`, id.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, ErrNotFound
	}
	return img, err
}

// AddImage records an image of an expense.
func (r *Repository) AddImage(ctx context.Context, img Image) (Image, error) {
	img.CreatedAt = time.Now().UTC()
	img.Filename = strings.TrimSpace(img.Filename)
	_, err := r.db.ExecContext(ctx, `INSERT INTO expense_images (id, expense_id, filename, content_type, size, kind, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		img.ID.String(), img.ExpenseID.String(), img.Filename, img.ContentType, img.Size, img.Kind, img.CreatedAt.Format(time.RFC3339Nano))
	return img, err
}

// SetImageKind changes the label of an attachment.
func (r *Repository) SetImageKind(ctx context.Context, id uuid.UUID, kind AttachmentKind) (Image, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE expense_images SET kind = ? WHERE id = ?`, kind, id.String())
	if err != nil {
		return Image{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Image{}, ErrNotFound
	}
	return r.GetImage(ctx, id)
}

// DeleteImage removes an image record.
func (r *Repository) DeleteImage(ctx context.Context, id uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM expense_images WHERE id = ?`, id.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ImageTrip returns the trip and the expense an image belongs to.
func (r *Repository) ImageTrip(ctx context.Context, id uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var tripID, expenseID string
	err := r.db.QueryRowContext(ctx, `SELECT e.trip_id, e.id FROM expense_images i JOIN expenses e ON e.id = i.expense_id WHERE i.id = ?`, id.String()).
		Scan(&tripID, &expenseID)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return uuid.MustParse(tripID), uuid.MustParse(expenseID), nil
}
