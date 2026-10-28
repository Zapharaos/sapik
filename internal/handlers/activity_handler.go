package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ListActivity handles GET /api/v1/trips/{tripID}/activity
//
// Entries about an expense are only listed for those who see the expense.
//
//	@Summary	History of a trip, most recent first
//	@Tags		trips
//	@Produce	json
//	@Param		tripID	path	string	true	"Trip ID"
//	@Param		expense	query	string	false	"Only this expense"
//	@Param		before	query	string	false	"Entries older than this date (the 'at' of the last entry received)"
//	@Param		limit	query	int		false	"At most this many entries (50 by default, 200 at most)"
//	@Success	200		{array}	activity.Entry
//	@Router		/api/v1/trips/{tripID}/activity [get]
func (h *Handler) ListActivity(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	f := activity.Filter{Viewer: accessFrom(r).Me}
	q := r.URL.Query()
	if v := q.Get("expense"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			render.BadRequest(w, r, errors.New("expense must be an id"))
			return
		}
		f.Expense = id
	}
	if v := q.Get("before"); v != "" {
		at, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			render.BadRequest(w, r, errors.New("before must be an RFC 3339 date"))
			return
		}
		f.Before = at
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	list, err := h.activity.List(r.Context(), tripID, f)
	if err != nil {
		render.Error(w, r, err, "List activity")
		return
	}
	render.JSON(w, r, list)
}

// record adds an entry to the history of its trip, by whoever made the
// request. A failure is logged: the change itself is done.
func (h *Handler) record(r *http.Request, t trip.Trip, e activity.Entry) {
	e.TripID = t.ID
	if u := userFrom(r); u != nil {
		id := u.ID
		e.ActorUser, e.ActorName = &id, u.Name
	} else {
		me := accessFor(sessionFrom(r), t).Me
		for _, p := range t.Participants {
			if p.ID == me {
				e.ActorName = p.Name
			}
		}
	}
	if err := h.activity.Record(context.WithoutCancel(r.Context()), e); err != nil {
		zap.L().Error("Could not record activity", zap.String("action", string(e.Action)), zap.Error(err))
	}
}

// recordExpense records a change to an expense (before is nil for a creation,
// after for a deletion).
func (h *Handler) recordExpense(r *http.Request, t trip.Trip, action activity.Action, before, after *expense.Expense) {
	e := activity.ForExpense(action, before, after, t)
	if action == activity.ExpenseUpdated && len(e.Changes) == 0 {
		return
	}
	h.record(r, t, e)
}

// recordAttachments records files added to or removed from an expense.
func (h *Handler) recordAttachments(r *http.Request, t trip.Trip, action activity.Action, target expense.Expense, names []string) {
	e := activity.ForExpense(action, &target, &target, t)
	change := activity.Change{Field: "attachments", To: strings.Join(names, ", ")}
	if action == activity.AttachmentRemoved {
		change.From, change.To = change.To, ""
	}
	e.Changes = []activity.Change{change}
	h.record(r, t, e)
}

// participantName returns the name of a participant of a trip ("" when unknown).
func participantName(t trip.Trip, id uuid.UUID) string {
	for _, p := range t.Participants {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}
