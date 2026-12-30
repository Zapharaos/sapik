package trip

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

// How people reach a trip: its owner, the participants linked to an account,
// and the secret link of each participant.

// nullUUID stores uuid.Nil as NULL.
func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id.String()
}

func parseNullUUID(s sql.NullString) *uuid.UUID {
	if !s.Valid {
		return nil
	}
	id, err := uuid.Parse(s.String)
	if err != nil {
		return nil
	}
	return &id
}

// AdoptOrphans gives the trips without owner (from before accounts) to an account.
func (r *Repository) AdoptOrphans(ctx context.Context, ownerID uuid.UUID) (int64, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE trips SET owner_id = ? WHERE owner_id IS NULL`, ownerID.String())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// SetLink stores the hash of a participant's new secret link, replacing
// (revoking) the previous one. A participant who is an account has no new link:
// it would open their personal expenses to someone else.
func (r *Repository) SetLink(ctx context.Context, tripID, participantID uuid.UUID, linkHash string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := claimedBy(ctx, tx, tripID, participantID)
	if err != nil {
		return err
	}
	if current != "" {
		return ErrClaimed
	}
	if _, err := tx.ExecContext(ctx, `UPDATE participants SET link_hash = ? WHERE id = ?`, linkHash, participantID.String()); err != nil {
		return err
	}
	// Whoever opened the previous link loses access.
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_participants WHERE participant_id = ?`, participantID.String()); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearLink revokes the secret link of a participant.
func (r *Repository) ClearLink(ctx context.Context, tripID, participantID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE participants SET link_hash = NULL WHERE id = ? AND trip_id = ?`, participantID.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_participants WHERE participant_id = ?`, participantID.String()); err != nil {
		return err
	}
	return tx.Commit()
}

// ParticipantByLink returns the participant whose secret link has this hash.
func (r *Repository) ParticipantByLink(ctx context.Context, linkHash string) (Participant, error) {
	var id, tripID string
	err := r.db.QueryRowContext(ctx, `SELECT id, trip_id FROM participants WHERE link_hash = ?`, linkHash).Scan(&id, &tripID)
	if errors.Is(err, sql.ErrNoRows) {
		return Participant{}, ErrNotFound
	}
	if err != nil {
		return Participant{}, err
	}
	list, err := r.Participants(ctx, uuid.MustParse(tripID))
	if err != nil {
		return Participant{}, err
	}
	for _, p := range list {
		if p.ID.String() == id {
			return p, nil
		}
	}
	return Participant{}, ErrNotFound
}

// claimedBy returns the account a participant is ("" for none).
func claimedBy(ctx context.Context, tx *sql.Tx, tripID, participantID uuid.UUID) (string, error) {
	var user sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT user_id FROM participants WHERE id = ? AND trip_id = ?`, participantID.String(), tripID.String()).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return user.String, err
}

// Claim links a participant to an account, which is then that participant in
// the trip (instead of any other one it was). Browsers that opened the
// participant's link lose access: only the account sees its expenses.
func (r *Repository) Claim(ctx context.Context, tripID, participantID, userID uuid.UUID) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	current, err := claimedBy(ctx, tx, tripID, participantID)
	if err != nil {
		return err
	}
	if current != "" && current != userID.String() {
		return ErrClaimed
	}
	if _, err := tx.ExecContext(ctx, `UPDATE participants SET user_id = NULL, link_hash = NULL WHERE trip_id = ? AND user_id = ? AND id <> ?`,
		tripID.String(), userID.String(), participantID.String()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE participants SET user_id = ? WHERE id = ?`, userID.String(), participantID.String()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_participants WHERE participant_id = ?`, participantID.String()); err != nil {
		return err
	}
	return tx.Commit()
}

// Unclaim unlinks a participant from its account; the link it had stays unusable.
func (r *Repository) Unclaim(ctx context.Context, tripID, participantID uuid.UUID) error {
	res, err := r.db.ExecContext(ctx, `UPDATE participants SET user_id = NULL, link_hash = NULL WHERE id = ? AND trip_id = ?`, participantID.String(), tripID.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
