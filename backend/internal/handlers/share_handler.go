package handlers

import (
	"errors"
	"github.com/Zapharaos/sapik-backend/internal/activity"
	"net/http"
	"slices"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// LinkResponse holds a new participant link.
type LinkResponse struct {
	// Token is only known now: the link is /join/{token}.
	Token string `json:"token"`
}

// CreateLink handles POST /api/v1/trips/{tripID}/participants/{participantID}/link
//
//	@Summary		Create the secret link of a participant (owner only)
//	@Description	Replaces the previous link, which stops working.
//	@Tags			participants
//	@Produce		json
//	@Param			tripID			path		string	true	"Trip ID"
//	@Param			participantID	path		string	true	"Participant ID"
//	@Success		201				{object}	LinkResponse
//	@Failure		409				{object}	render.ErrorResponse	"The participant is an account"
//	@Router			/api/v1/trips/{tripID}/participants/{participantID}/link [post]
func (h *Handler) CreateLink(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	token := auth.NewToken()
	if err := h.trips.SetLink(r.Context(), tripID, id, auth.HashToken(token)); err != nil {
		renderRepoError(w, r, err, "Create link")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.LinkCreated, Subject: participantName(tripFrom(r), id)})
	render.Created(w, r, LinkResponse{Token: token})
}

// DeleteLink handles DELETE /api/v1/trips/{tripID}/participants/{participantID}/link
//
//	@Summary	Revoke the secret link of a participant (owner only)
//	@Tags		participants
//	@Param		tripID			path	string	true	"Trip ID"
//	@Param		participantID	path	string	true	"Participant ID"
//	@Success	204
//	@Router		/api/v1/trips/{tripID}/participants/{participantID}/link [delete]
func (h *Handler) DeleteLink(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	if err := h.trips.ClearLink(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Delete link")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.LinkRevoked, Subject: participantName(tripFrom(r), id)})
	render.NoContent(w, r)
}

// Claim handles POST /api/v1/trips/{tripID}/participants/{participantID}/claim
//
//	@Summary	Be this participant in the trip (owner only, for a participant without account)
//	@Tags		participants
//	@Produce	json
//	@Param		tripID			path		string	true	"Trip ID"
//	@Param		participantID	path		string	true	"Participant ID"
//	@Success	200				{object}	trip.Trip
//	@Failure	409				{object}	render.ErrorResponse	"Already someone else's account"
//	@Router		/api/v1/trips/{tripID}/participants/{participantID}/claim [post]
func (h *Handler) Claim(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	if err := h.trips.Claim(r.Context(), tripID, id, userFrom(r).ID); err != nil {
		renderRepoError(w, r, err, "Claim participant")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.ParticipantLinked, Subject: participantName(tripFrom(r), id)})
	h.renderTrip(w, r, tripID)
}

// Unclaim handles DELETE /api/v1/trips/{tripID}/participants/{participantID}/claim
//
//	@Summary	Unlink a participant from its account (the owner, or that account)
//	@Tags		participants
//	@Produce	json
//	@Param		tripID			path		string	true	"Trip ID"
//	@Param		participantID	path		string	true	"Participant ID"
//	@Success	200				{object}	trip.Trip
//	@Failure	409				{object}	render.ErrorResponse	"The account has personal expenses: only it can leave"
//	@Router		/api/v1/trips/{tripID}/participants/{participantID}/claim [delete]
func (h *Handler) Unclaim(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	if !accessFrom(r).Owner && !h.isAccountOf(r, id) {
		render.Forbidden(w, r)
		return
	}
	// Otherwise the owner could open the personal expenses with a new link.
	if !h.isAccountOf(r, id) {
		list, err := h.expenses.List(r.Context(), tripID, expense.Visibility{Viewer: id})
		if err != nil {
			render.Error(w, r, err, "List expenses")
			return
		}
		if slices.ContainsFunc(list, func(e expense.Expense) bool { return e.Personal }) {
			render.Conflict(w, r, errors.New("this account has personal expenses in the trip: only it can leave it"))
			return
		}
	}
	if err := h.trips.Unclaim(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Unclaim participant")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.ParticipantUnlinked, Subject: participantName(tripFrom(r), id)})
	h.renderTrip(w, r, tripID)
}

// isAccountOf tells whether the signed-in account is a participant of the trip of the request.
func (h *Handler) isAccountOf(r *http.Request, participantID uuid.UUID) bool {
	u := userFrom(r)
	if u == nil {
		return false
	}
	for _, p := range tripFrom(r).Participants {
		if p.ID == participantID {
			return p.UserID != nil && *p.UserID == u.ID
		}
	}
	return false
}

// renderTrip sends a trip back as seen by the request.
func (h *Handler) renderTrip(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	t, err := h.trips.Get(r.Context(), id)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	decorate(r, &t)
	if !accessFor(sessionFrom(r), t).Allowed() {
		// Unlinked from the trip just now: nothing more to show.
		render.NotFound(w, r, trip.ErrNotFound)
		return
	}
	render.JSON(w, r, t)
}
