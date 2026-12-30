package auth

import (
	"context"
	"strings"
	"time"
)

// AuditEvent is an entry of the audit trail: a sign-in, a change to the
// security of an account or an administration change.
type AuditEvent struct {
	ID     int64     `json:"id"`
	At     time.Time `json:"at"`
	Event  string    `json:"event"`
	Failed bool      `json:"failed"`
	// Actor is the email of who acted, Target who or what it was done to.
	Actor     string `json:"actor"`
	Target    string `json:"target"`
	IP        string `json:"ip"`
	UserAgent string `json:"userAgent"`
}

// AuditFilter narrows the audit trail.
type AuditFilter struct {
	// Before lists the events older than this one (0 for the most recent).
	Before int64
	Event  string
	// Search is a part of the actor, the target or the address.
	Search string
}

// AuditPageSize is how many events ListAudit returns at most.
const AuditPageSize = 50

// auditIPDays is how long the address and the browser of an event are kept.
const auditIPDays = 30

// RecordAudit adds an event to the audit trail.
func (s *Store) RecordAudit(ctx context.Context, e AuditEvent) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit_events (at, event, failed, actor, target, ip, user_agent) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		time.Now().UTC().Format(time.RFC3339), e.Event, e.Failed, e.Actor, e.Target, e.IP, e.UserAgent)
	return err
}

// ListAudit returns the audit trail, most recent first.
func (s *Store) ListAudit(ctx context.Context, f AuditFilter) ([]AuditEvent, error) {
	query, args := `SELECT id, at, event, failed, actor, target, ip, user_agent FROM audit_events WHERE 1 = 1`, []any{}
	if f.Before > 0 {
		query += ` AND id < ?`
		args = append(args, f.Before)
	}
	if f.Event != "" {
		query += ` AND event = ?`
		args = append(args, f.Event)
	}
	if f.Search != "" {
		query += ` AND instr(lower(actor || ' ' || target || ' ' || ip), ?) > 0`
		args = append(args, strings.ToLower(f.Search))
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY id DESC LIMIT ?`, append(args, AuditPageSize)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []AuditEvent{}
	for rows.Next() {
		var e AuditEvent
		var at string
		if err := rows.Scan(&e.ID, &at, &e.Event, &e.Failed, &e.Actor, &e.Target, &e.IP, &e.UserAgent); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339, at)
		list = append(list, e)
	}
	return list, rows.Err()
}

// PruneAudit removes the events older than keepDays, and the addresses and
// browsers of those older than a month.
func (s *Store) PruneAudit(ctx context.Context, keepDays int) error {
	before := func(days int) string { return time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339) }
	if _, err := s.db.ExecContext(ctx, `DELETE FROM audit_events WHERE at < ?`, before(keepDays)); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE audit_events SET ip = '', user_agent = '' WHERE at < ? AND ip <> ''`, before(auditIPDays))
	return err
}
