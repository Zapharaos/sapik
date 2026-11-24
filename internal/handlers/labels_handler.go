package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// ImportLabelsInput picks categories and tags of another trip.
type ImportLabelsInput struct {
	// SourceTripID is a trip the request can see.
	SourceTripID uuid.UUID   `json:"sourceTripId"`
	CategoryIDs  []uuid.UUID `json:"categoryIds"`
	TagIDs       []uuid.UUID `json:"tagIds"`
}

// ImportLabelsResult tells what was added, and what the trip already had (by name).
type ImportLabelsResult struct {
	Categories int `json:"categories"`
	Tags       int `json:"tags"`
	Skipped    int `json:"skipped"`
}

// ImportLabels handles POST /api/v1/trips/{tripID}/labels/import
//
//	@Summary		Copy categories and tags of another trip
//	@Description	Adds the chosen categories and tags of a trip the user can see, with their icon and color. Those whose name the trip already has (ignoring case) are skipped.
//	@Tags			categories
//	@Accept			json
//	@Produce		json
//	@Param			tripID	path		string				true	"Trip ID"
//	@Param			input	body		ImportLabelsInput	true	"What to copy"
//	@Success		200		{object}	ImportLabelsResult
//	@Router			/api/v1/trips/{tripID}/labels/import [post]
func (h *Handler) ImportLabels(w http.ResponseWriter, r *http.Request) {
	var in ImportLabelsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	target := tripFrom(r)
	if in.SourceTripID == target.ID {
		render.BadRequest(w, r, errors.New("pick another trip"))
		return
	}
	// A trip out of reach is answered as missing, like everywhere else.
	source, err := h.trips.Get(r.Context(), in.SourceTripID)
	if err == nil && !accessFor(sessionFrom(r), source).Allowed() {
		err = trip.ErrNotFound
	}
	if err != nil {
		renderRepoError(w, r, err, "Get source trip")
		return
	}

	result := ImportLabelsResult{}
	names := map[string]bool{}
	for _, c := range target.Categories {
		names[strings.ToLower(c.Name)] = true
	}
	wanted := idSet(in.CategoryIDs)
	for _, c := range source.Categories {
		if !wanted[c.ID] {
			continue
		}
		if names[strings.ToLower(c.Name)] {
			result.Skipped++
			continue
		}
		added, err := h.trips.AddCategory(r.Context(), target.ID, trip.CategoryInput{Name: c.Name, Icon: c.Icon, Color: c.Color})
		if err != nil {
			render.Error(w, r, err, "Import category")
			return
		}
		names[strings.ToLower(c.Name)] = true
		result.Categories++
		h.record(r, target, activity.Entry{Action: activity.CategoryAdded, Subject: categoryLabel(added)})
	}

	wanted = idSet(in.TagIDs)
	for _, t := range source.Tags {
		if !wanted[t.ID] {
			continue
		}
		added, err := h.trips.AddTag(r.Context(), target.ID, trip.TagInput{Name: t.Name, Icon: t.Icon, Color: t.Color})
		if errors.Is(err, trip.ErrTagExists) {
			result.Skipped++
			continue
		}
		if err != nil {
			render.Error(w, r, err, "Import tag")
			return
		}
		result.Tags++
		h.record(r, target, activity.Entry{Action: activity.TagAdded, Subject: tagLabel(added)})
	}
	render.JSON(w, r, result)
}

func idSet(ids []uuid.UUID) map[uuid.UUID]bool {
	set := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}
