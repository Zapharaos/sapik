package handlers

import (
	"context"
	"errors"
	"fmt"
	"github.com/Zapharaos/sapik-backend/internal/activity"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/archive"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ImportResult is the trip created by an import, and what could not be imported.
type ImportResult struct {
	Trip     trip.Trip `json:"trip"`
	Imported int       `json:"imported"`
	// Skipped lists the expenses left out, with the reason ("Title: reason").
	Skipped           []string `json:"skipped"`
	Attachments       int      `json:"attachments"`
	FailedAttachments int      `json:"failedAttachments"`
}

// TricountImportInput is the share link of a Tricount, and whether to bring its attachments.
type TricountImportInput struct {
	Link  string `json:"link"`
	Files bool   `json:"files"`
}

// BackupTrip handles GET /api/v1/trips/{tripID}/backup
//
// The backup holds the trip, its participants, categories and expenses (every
// shared one, and the owner's personal ones), and the attachments unless
// files=false. It is imported back with POST /api/v1/trips/import.
//
//	@Summary	Back up a trip to a zip file
//	@Tags		trips
//	@Produce	application/zip
//	@Param		tripID	path	string	true	"Trip ID"
//	@Param		files	query	bool	false	"Include the attachments (default true)"
//	@Success	200
//	@Router		/api/v1/trips/{tripID}/backup [get]
func (h *Handler) BackupTrip(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	t, err := h.trips.Get(r.Context(), tripID)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	all, err := h.expenses.List(r.Context(), tripID, expense.Visibility{All: true})
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}
	// Someone else's personal expenses stay theirs.
	me := accessFrom(r).Me
	list := all[:0]
	for _, e := range all {
		if !e.Personal || e.PaidBy == me {
			list = append(list, e)
		}
	}

	withFiles := r.URL.Query().Get("files") != "false"
	a := archive.FromTrip(t, list, withFiles)
	if me != uuid.Nil {
		a.Trip.Me = me.String()
	}
	name := fmt.Sprintf("sapik-%s-%s.zip", fileSafe(t.Name), time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	err = archive.Write(w, a, func(id uuid.UUID) (io.ReadCloser, error) { return os.Open(h.imagePath(id)) })
	if err != nil {
		// The answer has started: the download ends up truncated.
		zap.L().Error("Trip backup failed", zap.String("tripID", tripID.String()), zap.Error(err))
	}
}

var unsafeFileChars = regexp.MustCompile(`[^\p{L}\p{N}_-]+`)

func fileSafe(name string) string {
	name = strings.Trim(unsafeFileChars.ReplaceAllString(name, "-"), "-")
	if name == "" {
		return "trip"
	}
	return name
}

// ImportTrip handles POST /api/v1/trips/import
//
// Creates a new trip, owned by the account, from a backup made by BackupTrip.
//
//	@Summary	Import a trip from a Sapik backup (multipart field "file"; "files"=false to leave the attachments out)
//	@Tags		trips
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		file	formData	file	true	"Backup (.zip)"
//	@Success	201		{object}	ImportResult
//	@Router		/api/v1/trips/import [post]
func (h *Handler) ImportTrip(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxImport)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		render.BadRequest(w, r, fmt.Errorf("invalid upload (at most %d MB): %w", h.maxImport>>20, err))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		render.BadRequest(w, r, errors.New(`no file in the "file" field`))
		return
	}
	defer file.Close()

	a, open, err := archive.Read(file, header.Size, h.maxUpload)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	if r.FormValue("files") == "false" {
		open = nil
	}
	h.restore(w, r, a, "sapik", open)
}

// ImportTricount handles POST /api/v1/trips/import/tricount
//
// Creates a new trip, owned by the account, from the share link of a Tricount.
//
//	@Summary	Import a trip from a shared Tricount
//	@Tags		trips
//	@Accept		json
//	@Produce	json
//	@Param		body	body		TricountImportInput	true	"Share link"
//	@Success	201		{object}	ImportResult
//	@Failure	502		{object}	render.ErrorResponse	"Tricount unavailable"
//	@Router		/api/v1/trips/import/tricount [post]
func (h *Handler) ImportTricount(w http.ResponseWriter, r *http.Request) {
	var in TricountImportInput
	if !decodeJSON(w, r, &in) {
		return
	}
	key, err := archive.TricountKey(in.Link)
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	a, err := h.tricount.Fetch(r.Context(), key)
	if errors.Is(err, archive.ErrTricountNotFound) {
		render.NotFound(w, r, err)
		return
	}
	if err != nil {
		render.BadGateway(w, r, err)
		return
	}

	var open func(string) (io.ReadCloser, error)
	if in.Files {
		open = func(file string) (io.ReadCloser, error) { return archive.Download(r.Context(), file, h.maxUpload) }
	}
	h.restore(w, r, a, "tricount", open)
}

// restore creates a trip from an archive, with the attachments read by open
// (none when nil). Expenses that do not hold together are left out and listed.
func (h *Handler) restore(w http.ResponseWriter, r *http.Request, a archive.Archive, source string, open func(string) (io.ReadCloser, error)) {
	ctx := r.Context()
	in, participants, categories, err := a.TripInput()
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}
	if len(categories) == 0 {
		categories = trip.DefaultCategories()
	}
	t, err := h.trips.Restore(ctx, in, participants, categories, a.TagInputs(), userFrom(r).ID)
	if err != nil {
		render.Error(w, r, err, "Create trip")
		return
	}

	result := ImportResult{Skipped: []string{}}
	participantRefs, categoryRefs := a.Refs(t)
	tagRefs := a.TagRefs(t)
	// Whoever made the backup gets their place back, with their personal expenses.
	if me, ok := a.MeIn(participantRefs); ok {
		if err := h.trips.Claim(ctx, t.ID, me, userFrom(r).ID); err != nil {
			zap.L().Warn("Could not link the imported participant", zap.Error(err))
		}
	}
	for _, x := range a.Expenses {
		e, err := x.Build(t, participantRefs, categoryRefs, tagRefs)
		if err != nil {
			result.Skipped = append(result.Skipped, fmt.Sprintf("%s: %v", strings.TrimSpace(x.Title), err))
			continue
		}
		if e.Brand != "" {
			if _, err := h.brands.Get(ctx, e.Brand); err != nil {
				e.Brand = ""
			}
		}
		saved, err := h.expenses.Save(ctx, e)
		if err != nil {
			h.dropTrip(context.WithoutCancel(ctx), t.ID)
			render.Error(w, r, err, "Save imported expense")
			return
		}
		result.Imported++

		for _, att := range x.Attachments {
			if open == nil || att.File == "" {
				continue
			}
			kind := att.Kind
			if !expense.ValidAttachmentKind(kind) {
				kind = expense.AttachmentNone
			}
			_, err := h.storeImage(r, saved.ID, att.Filename, kind, func() (io.ReadCloser, error) { return open(att.File) })
			if err != nil {
				result.FailedAttachments++
				zap.L().Warn("Attachment not imported", zap.String("file", att.Filename), zap.Error(err))
				continue
			}
			result.Attachments++
		}
	}

	if t, err = h.trips.Get(ctx, t.ID); err != nil {
		render.Error(w, r, err, "Get trip")
		return
	}
	h.record(r, t, activity.Entry{Action: activity.TripCreated, Subject: t.Name,
		Changes: []activity.Change{{Field: "importedFrom", To: source}}})
	decorate(r, &t)
	result.Trip = t
	zap.L().Info("Trip imported", zap.String("tripID", t.ID.String()), zap.Int("expenses", result.Imported),
		zap.Int("skipped", len(result.Skipped)), zap.Int("attachments", result.Attachments))
	render.Created(w, r, result)
}

// dropTrip deletes a trip being imported when the import fails.
func (h *Handler) dropTrip(ctx context.Context, id uuid.UUID) {
	images, _ := h.expenses.TripImageIDs(ctx, id)
	if err := h.trips.Delete(ctx, id); err != nil {
		zap.L().Error("Could not delete a failed import", zap.String("tripID", id.String()), zap.Error(err))
		return
	}
	h.removeImageFiles(images)
}
