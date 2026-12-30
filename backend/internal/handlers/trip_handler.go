package handlers

import (
	"database/sql"
	"errors"
	"github.com/Zapharaos/sapik-backend/internal/activity"
	"net/http"
	"strings"
	"sync"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// ListTrips handles GET /api/v1/trips
//
//	@Summary	List the trips the account owns or takes part in, and those of the participant links opened
//	@Tags		trips
//	@Produce	json
//	@Success	200	{array}	trip.Trip
//	@Router		/api/v1/trips [get]
func (h *Handler) ListTrips(w http.ResponseWriter, r *http.Request) {
	s := sessionFrom(r)
	userID := uuid.Nil
	if s.User != nil {
		userID = s.User.ID
	}
	trips, err := h.trips.ListFor(r.Context(), userID, s.Participants)
	if err != nil {
		render.Error(w, r, err, "List trips")
		return
	}
	for i := range trips {
		decorate(r, &trips[i])
	}
	render.JSON(w, r, trips)
}

// CreateTrip handles POST /api/v1/trips
//
//	@Summary	Create a trip (with its first participants and the default categories)
//	@Tags		trips
//	@Accept		json
//	@Produce	json
//	@Param		trip	body		trip.Input	true	"Trip"
//	@Success	201		{object}	trip.Trip
//	@Failure	400		{object}	render.ErrorResponse
//	@Router		/api/v1/trips [post]
func (h *Handler) CreateTrip(w http.ResponseWriter, r *http.Request) {
	var in trip.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	t, err := h.trips.Create(r.Context(), in, userFrom(r).ID)
	if err != nil {
		render.Error(w, r, err, "Create trip")
		return
	}
	h.record(r, t, activity.Entry{Action: activity.TripCreated, Subject: t.Name})
	decorate(r, &t)
	render.Created(w, r, t)
}

// GetTrip handles GET /api/v1/trips/{tripID}
//
//	@Summary	Get a trip
//	@Tags		trips
//	@Produce	json
//	@Param		tripID	path		string	true	"Trip ID"
//	@Success	200		{object}	trip.Trip
//	@Failure	404		{object}	render.ErrorResponse
//	@Router		/api/v1/trips/{tripID} [get]
func (h *Handler) GetTrip(w http.ResponseWriter, r *http.Request) {
	t := tripFrom(r)
	decorate(r, &t)
	render.JSON(w, r, t)
}

// UpdateTrip handles PUT /api/v1/trips/{tripID}
//
// Changing the trip currency recomputes the base amount of every expense.
//
//	@Summary	Update a trip
//	@Tags		trips
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string		true	"Trip ID"
//	@Param		trip	body		trip.Input	true	"Trip"
//	@Success	200		{object}	trip.Trip
//	@Router		/api/v1/trips/{tripID} [put]
func (h *Handler) UpdateTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		render.BadRequest(w, r, err)
		return
	}

	mu := h.tripLock(id)
	mu.Lock()
	defer mu.Unlock()
	before, err := h.trips.Get(r.Context(), id)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	// Converted before anything is saved: without a rate, nothing changes.
	var rebased []expense.Expense
	if before.Currency != in.Currency {
		after := before
		after.Currency = in.Currency
		rebased, err = h.rebasedExpenses(r, after)
		if errors.Is(err, rates.ErrUnavailable) {
			render.BadGateway(w, r, err)
			return
		}
		if err != nil {
			render.Error(w, r, err, "Convert expenses")
			return
		}
	}
	t, err := h.trips.Update(r.Context(), id, in, func(tx *sql.Tx) error {
		for _, e := range rebased {
			if _, err := expense.SaveTx(r.Context(), tx, e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		renderRepoError(w, r, err, "Update trip")
		return
	}
	if changes := activity.TripChanges(before, t); len(changes) > 0 {
		h.record(r, t, activity.Entry{Action: activity.TripUpdated, Subject: t.Name, Changes: changes})
	}
	decorate(r, &t)
	render.JSON(w, r, t)
}

// tripLock keeps the expenses of a trip from being saved (read lock) while its
// currency changes (write lock).
func (h *Handler) tripLock(id uuid.UUID) *sync.RWMutex {
	mu, _ := h.tripLocks.LoadOrStore(id, &sync.RWMutex{})
	return mu.(*sync.RWMutex)
}

// rebasedExpenses returns every expense of a trip rebuilt for its new
// currency, keeping the amounts as they were entered.
func (h *Handler) rebasedExpenses(r *http.Request, t trip.Trip) ([]expense.Expense, error) {
	list, err := h.expenses.List(r.Context(), t.ID, expense.Visibility{All: true})
	if err != nil {
		return nil, err
	}
	for i, e := range list {
		rebuilt, err := expense.Build(r.Context(), inputFromExpense(e), t, h.rates)
		if err != nil {
			return nil, err
		}
		rebuilt.ID = e.ID
		list[i] = rebuilt
	}
	return list, nil
}

// inputFromExpense turns a stored expense back into the input that produced it.
func inputFromExpense(e expense.Expense) expense.Input {
	amount := e.Amount
	in := expense.Input{
		Type:          e.Type,
		Title:         e.Title,
		Notes:         e.Notes,
		Brand:         e.Brand,
		Date:          e.Date,
		PaidBy:        e.PaidBy,
		PaymentMethod: e.PaymentMethod,
		Currency:      e.Currency,
		Amount:        &amount,
		AltCurrency:   e.AltCurrency,
		SplitMode:     e.SplitMode,
		CategoryIDs:   e.CategoryIDs,
		TagIDs:        e.TagIDs,
	}
	if e.RateSource == "manual" {
		alt := e.AltAmount
		in.AltAmount = &alt
	}
	for _, s := range e.Shares {
		in.Shares = append(in.Shares, expense.ShareInput{ParticipantID: s.ParticipantID, Value: s.Value})
	}
	return in
}

// ArchiveTrip handles POST /api/v1/trips/{tripID}/archive
//
//	@Summary	Archive a trip, or make it active again
//	@Tags		trips
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string				true	"Trip ID"
//	@Param		body	body		trip.ArchiveInput	true	"Archived or not"
//	@Success	200		{object}	trip.Trip
//	@Router		/api/v1/trips/{tripID}/archive [post]
func (h *Handler) ArchiveTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.ArchiveInput
	if !decodeJSON(w, r, &in) {
		return
	}
	t, err := h.trips.SetArchived(r.Context(), id, in.Archived)
	if err != nil {
		renderRepoError(w, r, err, "Archive trip")
		return
	}
	action := activity.TripRestored
	if in.Archived {
		action = activity.TripArchived
	}
	h.record(r, t, activity.Entry{Action: action, Subject: t.Name})
	decorate(r, &t)
	render.JSON(w, r, t)
}

// DuplicateTrip handles POST /api/v1/trips/{tripID}/duplicate
//
//	@Summary		Duplicate a trip
//	@Description	Copies the settings, participants and categories of a trip into a new one, without expenses nor dates.
//	@Tags			trips
//	@Accept			json
//	@Produce		json
//	@Param			tripID	path		string				true	"Trip ID"
//	@Param			body	body		trip.DuplicateInput	false	"Name of the copy"
//	@Success		201		{object}	trip.Trip
//	@Router			/api/v1/trips/{tripID}/duplicate [post]
func (h *Handler) DuplicateTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.DuplicateInput
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	t, err := h.trips.Duplicate(r.Context(), id, in.Name, userFrom(r).ID)
	if err != nil {
		renderRepoError(w, r, err, "Duplicate trip")
		return
	}
	h.record(r, t, activity.Entry{Action: activity.TripCreated, Subject: t.Name,
		Changes: []activity.Change{{Field: "duplicateOf", To: tripFrom(r).Name}}})
	decorate(r, &t)
	render.Created(w, r, t)
}

// DeleteTrip handles DELETE /api/v1/trips/{tripID}
//
//	@Summary	Delete a trip and all its expenses and pictures
//	@Tags		trips
//	@Param		tripID	path	string	true	"Trip ID"
//	@Success	204
//	@Router		/api/v1/trips/{tripID} [delete]
func (h *Handler) DeleteTrip(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	images, err := h.expenses.TripImageIDs(r.Context(), id)
	if err != nil {
		render.Error(w, r, err, "List trip images")
		return
	}
	if err := h.trips.Delete(r.Context(), id); err != nil {
		renderRepoError(w, r, err, "Delete trip")
		return
	}
	h.removeImageFiles(images)
	render.NoContent(w, r)
}

// AddParticipant handles POST /api/v1/trips/{tripID}/participants
//
//	@Summary	Add a participant
//	@Tags		participants
//	@Accept		json
//	@Produce	json
//	@Param		tripID		path		string					true	"Trip ID"
//	@Param		participant	body		trip.ParticipantInput	true	"Participant"
//	@Success	201			{object}	trip.Participant
//	@Router		/api/v1/trips/{tripID}/participants [post]
func (h *Handler) AddParticipant(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.ParticipantInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}
	if _, err := h.trips.Get(r.Context(), tripID); err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	p, err := h.trips.AddParticipant(r.Context(), tripID, in)
	if err != nil {
		render.Error(w, r, err, "Add participant")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.ParticipantAdded, Subject: p.Name})
	render.Created(w, r, p)
}

// UpdateParticipant handles PUT /api/v1/trips/{tripID}/participants/{participantID}
//
//	@Summary	Update a participant
//	@Tags		participants
//	@Accept		json
//	@Produce	json
//	@Param		tripID			path		string					true	"Trip ID"
//	@Param		participantID	path		string					true	"Participant ID"
//	@Param		participant		body		trip.ParticipantInput	true	"Participant"
//	@Success	200				{object}	trip.Participant
//	@Router		/api/v1/trips/{tripID}/participants/{participantID} [put]
func (h *Handler) UpdateParticipant(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	var in trip.ParticipantInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}
	p, err := h.trips.UpdateParticipant(r.Context(), tripID, id, in)
	if err != nil {
		renderRepoError(w, r, err, "Update participant")
		return
	}
	if old := participantName(tripFrom(r), id); old != p.Name {
		h.record(r, tripFrom(r), activity.Entry{Action: activity.ParticipantUpdated, Subject: p.Name,
			Changes: []activity.Change{{Field: "name", From: old, To: p.Name}}})
	}
	render.JSON(w, r, p)
}

// DeleteParticipant handles DELETE /api/v1/trips/{tripID}/participants/{participantID}
//
//	@Summary	Delete a participant (only when no expense references them)
//	@Tags		participants
//	@Param		tripID			path	string	true	"Trip ID"
//	@Param		participantID	path	string	true	"Participant ID"
//	@Success	204
//	@Failure	409	{object}	render.ErrorResponse
//	@Router		/api/v1/trips/{tripID}/participants/{participantID} [delete]
func (h *Handler) DeleteParticipant(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "participantID")
	if !ok {
		return
	}
	if err := h.trips.DeleteParticipant(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Delete participant")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.ParticipantRemoved, Subject: participantName(tripFrom(r), id)})
	render.NoContent(w, r)
}

// AddCategory handles POST /api/v1/trips/{tripID}/categories
//
//	@Summary	Add a category
//	@Tags		categories
//	@Accept		json
//	@Produce	json
//	@Param		tripID		path		string				true	"Trip ID"
//	@Param		category	body		trip.CategoryInput	true	"Category"
//	@Success	201			{object}	trip.Category
//	@Router		/api/v1/trips/{tripID}/categories [post]
func (h *Handler) AddCategory(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.CategoryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}
	if _, err := h.trips.Get(r.Context(), tripID); err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	c, err := h.trips.AddCategory(r.Context(), tripID, in)
	if err != nil {
		render.Error(w, r, err, "Add category")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.CategoryAdded, Subject: categoryLabel(c)})
	render.Created(w, r, c)
}

// UpdateCategory handles PUT /api/v1/trips/{tripID}/categories/{categoryID}
//
//	@Summary	Update a category
//	@Tags		categories
//	@Accept		json
//	@Produce	json
//	@Param		tripID		path		string				true	"Trip ID"
//	@Param		categoryID	path		string				true	"Category ID"
//	@Param		category	body		trip.CategoryInput	true	"Category"
//	@Success	200			{object}	trip.Category
//	@Router		/api/v1/trips/{tripID}/categories/{categoryID} [put]
func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "categoryID")
	if !ok {
		return
	}
	var in trip.CategoryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}
	c, err := h.trips.UpdateCategory(r.Context(), tripID, id, in)
	if err != nil {
		renderRepoError(w, r, err, "Update category")
		return
	}
	for _, old := range tripFrom(r).Categories {
		if old.ID == id && categoryLabel(old) != categoryLabel(c) {
			h.record(r, tripFrom(r), activity.Entry{Action: activity.CategoryUpdated, Subject: categoryLabel(c),
				Changes: []activity.Change{{Field: "name", From: categoryLabel(old), To: categoryLabel(c)}}})
		}
	}
	render.JSON(w, r, c)
}

// DeleteCategory handles DELETE /api/v1/trips/{tripID}/categories/{categoryID}
//
//	@Summary	Delete a category (expenses keep their other categories)
//	@Tags		categories
//	@Param		tripID		path	string	true	"Trip ID"
//	@Param		categoryID	path	string	true	"Category ID"
//	@Success	204
//	@Router		/api/v1/trips/{tripID}/categories/{categoryID} [delete]
func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "categoryID")
	if !ok {
		return
	}
	if err := h.trips.DeleteCategory(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Delete category")
		return
	}
	for _, old := range tripFrom(r).Categories {
		if old.ID == id {
			h.record(r, tripFrom(r), activity.Entry{Action: activity.CategoryRemoved, Subject: categoryLabel(old)})
		}
	}
	render.NoContent(w, r)
}

// AddTag handles POST /api/v1/trips/{tripID}/tags
//
//	@Summary	Add a tag
//	@Tags		tags
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string			true	"Trip ID"
//	@Param		tag		body		trip.TagInput	true	"Tag"
//	@Success	201		{object}	trip.Tag
//	@Failure	409		{object}	render.ErrorResponse	"A tag of that name exists"
//	@Router		/api/v1/trips/{tripID}/tags [post]
func (h *Handler) AddTag(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	var in trip.TagInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	tag, err := h.trips.AddTag(r.Context(), tripID, in)
	if err != nil {
		renderTagError(w, r, err, "Add tag")
		return
	}
	h.record(r, tripFrom(r), activity.Entry{Action: activity.TagAdded, Subject: tagLabel(tag)})
	render.Created(w, r, tag)
}

// UpdateTag handles PUT /api/v1/trips/{tripID}/tags/{tagID}
//
//	@Summary	Rename or move a tag
//	@Tags		tags
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string			true	"Trip ID"
//	@Param		tagID	path		string			true	"Tag ID"
//	@Param		tag		body		trip.TagInput	true	"Tag"
//	@Success	200		{object}	trip.Tag
//	@Failure	409		{object}	render.ErrorResponse	"A tag of that name exists"
//	@Router		/api/v1/trips/{tripID}/tags/{tagID} [put]
func (h *Handler) UpdateTag(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "tagID")
	if !ok {
		return
	}
	var in trip.TagInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	tag, err := h.trips.UpdateTag(r.Context(), tripID, id, in)
	if err != nil {
		renderTagError(w, r, err, "Update tag")
		return
	}
	for _, old := range tripFrom(r).Tags {
		if old.ID == id && tagLabel(old) != tagLabel(tag) {
			h.record(r, tripFrom(r), activity.Entry{Action: activity.TagUpdated, Subject: tagLabel(tag),
				Changes: []activity.Change{{Field: "name", From: tagLabel(old), To: tagLabel(tag)}}})
		}
	}
	render.JSON(w, r, tag)
}

// DeleteTag handles DELETE /api/v1/trips/{tripID}/tags/{tagID}
//
//	@Summary	Delete a tag (its expenses lose it)
//	@Tags		tags
//	@Param		tripID	path	string	true	"Trip ID"
//	@Param		tagID	path	string	true	"Tag ID"
//	@Success	204
//	@Router		/api/v1/trips/{tripID}/tags/{tagID} [delete]
func (h *Handler) DeleteTag(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "tagID")
	if !ok {
		return
	}
	if err := h.trips.DeleteTag(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Delete tag")
		return
	}
	for _, old := range tripFrom(r).Tags {
		if old.ID == id {
			h.record(r, tripFrom(r), activity.Entry{Action: activity.TagRemoved, Subject: tagLabel(old)})
		}
	}
	render.NoContent(w, r)
}

func renderTagError(w http.ResponseWriter, r *http.Request, err error, msg string) {
	if errors.Is(err, trip.ErrTagExists) {
		render.Conflict(w, r, err)
		return
	}
	renderRepoError(w, r, err, msg)
}

// parseTripChild parses the trip ID and the ID of one of its children.
func categoryLabel(c trip.Category) string {
	return strings.TrimSpace(c.Icon + " " + c.Name)
}

func tagLabel(t trip.Tag) string {
	return strings.TrimSpace(t.Icon + " " + t.Name)
}

func parseTripChild(w http.ResponseWriter, r *http.Request, key string) (uuid.UUID, uuid.UUID, bool) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}
	id, ok := ParseParamUUID(w, r, key)
	return tripID, id, ok
}
