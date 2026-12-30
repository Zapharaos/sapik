package trip

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Repository persists trips, participants and categories.
type Repository struct {
	db *sql.DB
}

// NewRepository creates a trip repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const tripColumns = `t.id, t.name, t.description, t.emoji, t.currency, t.alt_currency, t.start_date, t.end_date, t.created_at, t.updated_at, t.archived_at, t.owner_id,
	(SELECT COUNT(*) FROM expenses e WHERE e.trip_id = t.id AND e.personal = 0),
	(SELECT COALESCE(SUM(e.base_amount), 0) FROM expenses e WHERE e.trip_id = t.id AND e.type = 'expense' AND e.personal = 0)`

type scanner interface {
	Scan(dest ...any) error
}

func scanTrip(row scanner) (Trip, error) {
	var t Trip
	var id, createdAt, updatedAt string
	var owner sql.NullString
	err := row.Scan(&id, &t.Name, &t.Description, &t.Emoji, &t.Currency, &t.AltCurrency, &t.StartDate, &t.EndDate,
		&createdAt, &updatedAt, &t.ArchivedAt, &owner, &t.ExpenseCount, &t.Total)
	if err != nil {
		return Trip{}, err
	}
	t.ID = uuid.MustParse(id)
	t.OwnerID = parseNullUUID(owner)
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
	t.Participants = []Participant{}
	t.Categories = []Category{}
	t.Tags = []Tag{}
	return t, nil
}

// ListFor returns the trips an account owns or takes part in, and those of
// the participants a session opened the links of (userID may be uuid.Nil),
// most recent first, with participants and categories.
func (r *Repository) ListFor(ctx context.Context, userID uuid.UUID, participants []uuid.UUID) ([]Trip, error) {
	ids := make([]string, len(participants))
	for i, p := range participants {
		ids[i] = p.String()
	}
	encoded, _ := json.Marshal(ids)
	rows, err := r.db.QueryContext(ctx, `SELECT `+tripColumns+` FROM trips t
		WHERE t.owner_id = ?1 OR EXISTS (SELECT 1 FROM participants p WHERE p.trip_id = t.id
			AND (p.user_id = ?1 OR p.id IN (SELECT value FROM json_each(?2))))
		ORDER BY CASE WHEN t.start_date = '' THEN t.created_at ELSE t.start_date END DESC`, userID.String(), string(encoded))
	if err != nil {
		return nil, err
	}
	trips := []Trip{}
	for rows.Next() {
		t, err := scanTrip(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		trips = append(trips, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range trips {
		if err := r.loadChildren(ctx, &trips[i]); err != nil {
			return nil, err
		}
	}
	return trips, nil
}

// Get returns a trip with its participants and categories.
func (r *Repository) Get(ctx context.Context, id uuid.UUID) (Trip, error) {
	t, err := scanTrip(r.db.QueryRowContext(ctx, `SELECT `+tripColumns+` FROM trips t WHERE t.id = ?`, id.String()))
	if errors.Is(err, sql.ErrNoRows) {
		return Trip{}, ErrNotFound
	}
	if err != nil {
		return Trip{}, err
	}
	if err := r.loadChildren(ctx, &t); err != nil {
		return Trip{}, err
	}
	return t, nil
}

func (r *Repository) loadChildren(ctx context.Context, t *Trip) error {
	var err error
	if t.Participants, err = r.Participants(ctx, t.ID); err != nil {
		return err
	}
	if t.Categories, err = r.Categories(ctx, t.ID); err != nil {
		return err
	}
	t.Tags, err = r.Tags(ctx, t.ID)
	return err
}

// Create inserts a trip owned by an account, its first participants and the
// default categories.
func (r *Repository) Create(ctx context.Context, in Input, ownerID uuid.UUID) (Trip, error) {
	participants := make([]ParticipantInput, 0, len(in.Participants))
	for _, name := range in.Participants {
		participants = append(participants, ParticipantInput{Name: name})
	}
	return r.Restore(ctx, in, participants, DefaultCategories(), nil, ownerID)
}

// Restore inserts a trip owned by an account with the given participants,
// categories and tags, in that order (an empty color takes the next one of the
// palette). It is how imported trips are created.
func (r *Repository) Restore(ctx context.Context, in Input, participants []ParticipantInput, categories []CategoryInput, tags []TagInput, ownerID uuid.UUID) (Trip, error) {
	id := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Trip{}, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `INSERT INTO trips (id, name, description, emoji, currency, alt_currency, start_date, end_date, owner_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id.String(), in.Name, in.Description, in.Emoji, in.Currency, in.AltCurrency, in.StartDate, in.EndDate, nullUUID(ownerID), now, now)
	if err != nil {
		return Trip{}, err
	}

	position := 0
	for _, p := range participants {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		color := p.Color
		if color == "" {
			color = participantColors[position%len(participantColors)]
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO participants (id, trip_id, name, color, position, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), id.String(), name, color, position, now)
		if err != nil {
			return Trip{}, err
		}
		position++
	}

	for i, c := range categories {
		_, err = tx.ExecContext(ctx, `INSERT INTO categories (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), id.String(), strings.TrimSpace(c.Name), c.Icon, c.Color, i)
		if err != nil {
			return Trip{}, err
		}
	}
	for i, tag := range tags {
		_, err = tx.ExecContext(ctx, `INSERT INTO tags (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), id.String(), tag.Name, tag.Icon, tag.Color, i)
		if err != nil {
			return Trip{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return Trip{}, err
	}
	return r.Get(ctx, id)
}

// Update edits a trip.
//
// also runs in the same transaction: what depends on the trip changes with
// it, or nothing does.
func (r *Repository) Update(ctx context.Context, id uuid.UUID, in Input, also func(tx *sql.Tx) error) (Trip, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Trip{}, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE trips SET name = ?, description = ?, emoji = ?, currency = ?, alt_currency = ?, start_date = ?, end_date = ?, updated_at = ?
		WHERE id = ?`,
		in.Name, in.Description, in.Emoji, in.Currency, in.AltCurrency, in.StartDate, in.EndDate, time.Now().UTC().Format(time.RFC3339Nano), id.String())
	if err != nil {
		return Trip{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Trip{}, ErrNotFound
	}
	if err := also(tx); err != nil {
		return Trip{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trip{}, err
	}
	return r.Get(ctx, id)
}

// SetArchived archives a trip, or makes it active again.
func (r *Repository) SetArchived(ctx context.Context, id uuid.UUID, archived bool) (Trip, error) {
	archivedAt := ""
	if archived {
		archivedAt = time.Now().UTC().Format(time.RFC3339)
	}
	res, err := r.db.ExecContext(ctx, `UPDATE trips SET archived_at = ?, updated_at = ? WHERE id = ?`,
		archivedAt, time.Now().UTC().Format(time.RFC3339Nano), id.String())
	if err != nil {
		return Trip{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Trip{}, ErrNotFound
	}
	return r.Get(ctx, id)
}

// Duplicate creates a new trip with the same settings, participants and
// categories as an existing one, without its expenses: the same group can
// set off on a new trip. The copy belongs to ownerID, who stays the
// participant they were.
func (r *Repository) Duplicate(ctx context.Context, id uuid.UUID, name string, ownerID uuid.UUID) (Trip, error) {
	source, err := r.Get(ctx, id)
	if err != nil {
		return Trip{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = source.Name
	}

	copyID := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return Trip{}, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `INSERT INTO trips (id, name, description, emoji, currency, alt_currency, start_date, end_date, owner_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, '', '', ?, ?, ?)`,
		copyID.String(), name, source.Description, source.Emoji, source.Currency, source.AltCurrency, nullUUID(ownerID), now, now)
	if err != nil {
		return Trip{}, err
	}
	for _, p := range source.Participants {
		var user any
		if p.UserID != nil && *p.UserID == ownerID {
			user = ownerID.String()
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO participants (id, trip_id, name, color, position, user_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), copyID.String(), p.Name, p.Color, p.Position, user, now)
		if err != nil {
			return Trip{}, err
		}
	}
	for _, c := range source.Categories {
		_, err = tx.ExecContext(ctx, `INSERT INTO categories (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), copyID.String(), c.Name, c.Icon, c.Color, c.Position)
		if err != nil {
			return Trip{}, err
		}
	}
	for _, tag := range source.Tags {
		_, err = tx.ExecContext(ctx, `INSERT INTO tags (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
			uuid.NewString(), copyID.String(), tag.Name, tag.Icon, tag.Color, tag.Position)
		if err != nil {
			return Trip{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Trip{}, err
	}
	return r.Get(ctx, copyID)
}

// Delete removes a trip and everything it contains.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Shares reference participants without cascade, so expenses go first.
	if _, err := tx.ExecContext(ctx, `DELETE FROM expenses WHERE trip_id = ?`, id.String()); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM trips WHERE id = ?`, id.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// Participants returns the participants of a trip, in display order.
func (r *Repository) Participants(ctx context.Context, tripID uuid.UUID) ([]Participant, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT p.id, p.name, p.color, p.position, p.user_id, COALESCE(u.name, ''), p.link_hash IS NOT NULL
		FROM participants p LEFT JOIN users u ON u.id = p.user_id
		WHERE p.trip_id = ? ORDER BY p.position, p.created_at`, tripID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Participant{}
	for rows.Next() {
		p := Participant{TripID: tripID}
		var id string
		var user sql.NullString
		if err := rows.Scan(&id, &p.Name, &p.Color, &p.Position, &user, &p.UserName, &p.HasLink); err != nil {
			return nil, err
		}
		p.ID = uuid.MustParse(id)
		p.UserID = parseNullUUID(user)
		list = append(list, p)
	}
	return list, rows.Err()
}

// AddParticipant adds a participant at the end of the list.
func (r *Repository) AddParticipant(ctx context.Context, tripID uuid.UUID, in ParticipantInput) (Participant, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM participants WHERE trip_id = ?`, tripID.String()).Scan(&count); err != nil {
		return Participant{}, err
	}
	p := Participant{ID: uuid.New(), TripID: tripID, Name: in.Name, Color: in.Color, Position: count}
	if p.Color == "" {
		p.Color = participantColors[count%len(participantColors)]
	}
	if in.Position != nil {
		p.Position = *in.Position
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO participants (id, trip_id, name, color, position, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		p.ID.String(), tripID.String(), p.Name, p.Color, p.Position, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return Participant{}, err
	}
	return p, nil
}

// UpdateParticipant renames or recolors a participant.
func (r *Repository) UpdateParticipant(ctx context.Context, tripID, id uuid.UUID, in ParticipantInput) (Participant, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE participants SET name = ?, color = COALESCE(NULLIF(?, ''), color), position = COALESCE(?, position)
		WHERE id = ? AND trip_id = ?`, in.Name, in.Color, in.Position, id.String(), tripID.String())
	if err != nil {
		return Participant{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Participant{}, ErrNotFound
	}
	list, err := r.Participants(ctx, tripID)
	if err != nil {
		return Participant{}, err
	}
	for _, p := range list {
		if p.ID == id {
			return p, nil
		}
	}
	return Participant{}, ErrNotFound
}

// DeleteParticipant removes a participant who has no expense.
func (r *Repository) DeleteParticipant(ctx context.Context, tripID, id uuid.UUID) error {
	var used int
	err := r.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM expenses WHERE paid_by = ?) + (SELECT COUNT(*) FROM expense_shares WHERE participant_id = ?)`,
		id.String(), id.String()).Scan(&used)
	if err != nil {
		return err
	}
	if used > 0 {
		return ErrInUse
	}
	res, err := r.db.ExecContext(ctx, `DELETE FROM participants WHERE id = ? AND trip_id = ?`, id.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Categories returns the categories of a trip, in display order.
func (r *Repository) Categories(ctx context.Context, tripID uuid.UUID) ([]Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, icon, color, position FROM categories WHERE trip_id = ? ORDER BY position, name`, tripID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Category{}
	for rows.Next() {
		c := Category{TripID: tripID}
		var id string
		if err := rows.Scan(&id, &c.Name, &c.Icon, &c.Color, &c.Position); err != nil {
			return nil, err
		}
		c.ID = uuid.MustParse(id)
		list = append(list, c)
	}
	return list, rows.Err()
}

// AddCategory adds a category at the end of the list.
func (r *Repository) AddCategory(ctx context.Context, tripID uuid.UUID, in CategoryInput) (Category, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories WHERE trip_id = ?`, tripID.String()).Scan(&count); err != nil {
		return Category{}, err
	}
	c := Category{ID: uuid.New(), TripID: tripID, Name: in.Name, Icon: in.Icon, Color: in.Color, Position: count}
	if in.Position != nil {
		c.Position = *in.Position
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO categories (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
		c.ID.String(), tripID.String(), c.Name, c.Icon, c.Color, c.Position)
	if err != nil {
		return Category{}, err
	}
	return c, nil
}

// UpdateCategory edits a category.
func (r *Repository) UpdateCategory(ctx context.Context, tripID, id uuid.UUID, in CategoryInput) (Category, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE categories SET name = ?, icon = ?, color = ?, position = COALESCE(?, position) WHERE id = ? AND trip_id = ?`,
		in.Name, in.Icon, in.Color, in.Position, id.String(), tripID.String())
	if err != nil {
		return Category{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Category{}, ErrNotFound
	}
	list, err := r.Categories(ctx, tripID)
	if err != nil {
		return Category{}, err
	}
	for _, c := range list {
		if c.ID == id {
			return c, nil
		}
	}
	return Category{}, ErrNotFound
}

// DeleteCategory removes a category from the trip and from its expenses.
func (r *Repository) DeleteCategory(ctx context.Context, tripID, id uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM categories WHERE id = ? AND trip_id = ?`, id.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Tags returns the tags of a trip, in display order.
func (r *Repository) Tags(ctx context.Context, tripID uuid.UUID) ([]Tag, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, icon, color, position FROM tags WHERE trip_id = ? ORDER BY position, name`, tripID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Tag{}
	for rows.Next() {
		t := Tag{TripID: tripID}
		var id string
		if err := rows.Scan(&id, &t.Name, &t.Icon, &t.Color, &t.Position); err != nil {
			return nil, err
		}
		t.ID = uuid.MustParse(id)
		list = append(list, t)
	}
	return list, rows.Err()
}

// AddTag adds a tag at the end of the list. ErrTagExists when the trip has one of that name.
func (r *Repository) AddTag(ctx context.Context, tripID uuid.UUID, in TagInput) (Tag, error) {
	var count int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags WHERE trip_id = ?`, tripID.String()).Scan(&count); err != nil {
		return Tag{}, err
	}
	t := Tag{ID: uuid.New(), TripID: tripID, Name: in.Name, Icon: in.Icon, Color: in.Color, Position: count}
	if in.Position != nil {
		t.Position = *in.Position
	}
	if err := r.checkTagName(ctx, tripID, uuid.Nil, in.Name); err != nil {
		return Tag{}, err
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO tags (id, trip_id, name, icon, color, position) VALUES (?, ?, ?, ?, ?, ?)`,
		t.ID.String(), tripID.String(), t.Name, t.Icon, t.Color, t.Position)
	if err != nil {
		return Tag{}, err
	}
	return t, nil
}

// UpdateTag renames (or moves) a tag. ErrTagExists when another tag has that name.
func (r *Repository) UpdateTag(ctx context.Context, tripID, id uuid.UUID, in TagInput) (Tag, error) {
	if err := r.checkTagName(ctx, tripID, id, in.Name); err != nil {
		return Tag{}, err
	}
	res, err := r.db.ExecContext(ctx, `UPDATE tags SET name = ?, icon = ?, color = ?, position = COALESCE(?, position) WHERE id = ? AND trip_id = ?`,
		in.Name, in.Icon, in.Color, in.Position, id.String(), tripID.String())
	if err != nil {
		return Tag{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Tag{}, ErrNotFound
	}
	list, err := r.Tags(ctx, tripID)
	if err != nil {
		return Tag{}, err
	}
	for _, t := range list {
		if t.ID == id {
			return t, nil
		}
	}
	return Tag{}, ErrNotFound
}

// DeleteTag removes a tag from the trip and from its expenses.
func (r *Repository) DeleteTag(ctx context.Context, tripID, id uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM tags WHERE id = ? AND trip_id = ?`, id.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// checkTagName returns ErrTagExists when another tag of the trip has this name (ignoring case).
func (r *Repository) checkTagName(ctx context.Context, tripID, except uuid.UUID, name string) error {
	var count int
	err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tags WHERE trip_id = ? AND id != ? AND name = ? COLLATE NOCASE`,
		tripID.String(), except.String(), name).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrTagExists
	}
	return nil
}
