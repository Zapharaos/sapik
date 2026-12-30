package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/archive"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// ListExpenses handles GET /api/v1/trips/{tripID}/expenses
//
// A participant only sees the expenses they paid or share (their personal
// ones included); the owner of a trip who is no participant sees every
// shared one.
//
//	@Summary	List the expenses of a trip, most recent first
//	@Tags		expenses
//	@Produce	json
//	@Param		tripID	path	string	true	"Trip ID"
//	@Success	200		{array}	expense.Expense
//	@Router		/api/v1/trips/{tripID}/expenses [get]
func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	list, err := h.expenses.List(r.Context(), tripID, expense.Visibility{Viewer: accessFrom(r).Me})
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}
	render.JSON(w, r, list)
}

// GetExpense handles GET /api/v1/trips/{tripID}/expenses/{expenseID}
//
//	@Summary	Get an expense
//	@Tags		expenses
//	@Produce	json
//	@Param		tripID		path		string	true	"Trip ID"
//	@Param		expenseID	path		string	true	"Expense ID"
//	@Success	200			{object}	expense.Expense
//	@Router		/api/v1/trips/{tripID}/expenses/{expenseID} [get]
func (h *Handler) GetExpense(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "expenseID")
	if !ok {
		return
	}
	e, ok := h.visibleExpense(w, r, tripID, id)
	if !ok {
		return
	}
	render.JSON(w, r, e)
}

// CreateExpense handles POST /api/v1/trips/{tripID}/expenses
//
// Send amount and/or altAmount: with both, the rate is derived from them;
// with one, the other is converted at the rate of the expense date and time.
//
//	@Summary	Create an expense
//	@Tags		expenses
//	@Accept		json
//	@Produce	json
//	@Param		tripID	path		string			true	"Trip ID"
//	@Param		expense	body		expense.Input	true	"Expense"
//	@Success	201		{object}	expense.Expense
//	@Failure	400		{object}	render.ErrorResponse
//	@Failure	502		{object}	render.ErrorResponse	"Exchange rate unavailable"
//	@Router		/api/v1/trips/{tripID}/expenses [post]
func (h *Handler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	h.saveExpense(w, r, tripID, nil)
}

// UpdateExpense handles PUT /api/v1/trips/{tripID}/expenses/{expenseID}
//
//	@Summary	Update an expense
//	@Tags		expenses
//	@Accept		json
//	@Produce	json
//	@Param		tripID		path		string			true	"Trip ID"
//	@Param		expenseID	path		string			true	"Expense ID"
//	@Param		expense		body		expense.Input	true	"Expense"
//	@Success	200			{object}	expense.Expense
//	@Router		/api/v1/trips/{tripID}/expenses/{expenseID} [put]
func (h *Handler) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "expenseID")
	if !ok {
		return
	}
	before, ok := h.visibleExpense(w, r, tripID, id)
	if !ok {
		return
	}
	h.saveExpense(w, r, tripID, &before)
}

// saveExpense creates an expense, or updates the one given as it was.
func (h *Handler) saveExpense(w http.ResponseWriter, r *http.Request, tripID uuid.UUID, before *expense.Expense) {
	var in expense.Input
	if !decodeJSON(w, r, &in) {
		return
	}
	mu := h.tripLock(tripID)
	mu.RLock()
	defer mu.RUnlock()
	t, err := h.trips.Get(r.Context(), tripID)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	if b := strings.TrimSpace(in.Brand); b != "" {
		if _, err := h.brands.Get(r.Context(), b); err != nil {
			render.BadRequest(w, r, fmt.Errorf("unknown brand %q", b))
			return
		}
	}

	e, err := expense.Build(r.Context(), in, t, h.rates)
	if errors.Is(err, rates.ErrUnavailable) {
		render.BadGateway(w, r, err)
		return
	}
	if err != nil {
		render.BadRequest(w, r, err)
		return
	}

	if before != nil {
		e.ID = before.ID
	}
	saved, err := h.expenses.Save(r.Context(), e)
	if err != nil {
		renderRepoError(w, r, err, "Save expense")
		return
	}
	if before == nil {
		h.recordExpense(r, t, activity.ExpenseCreated, nil, &saved)
		render.Created(w, r, saved)
		return
	}
	h.recordExpense(r, t, activity.ExpenseUpdated, before, &saved)
	render.JSON(w, r, saved)
}

// DeleteExpense handles DELETE /api/v1/trips/{tripID}/expenses/{expenseID}
//
//	@Summary	Delete an expense and its pictures
//	@Tags		expenses
//	@Param		tripID		path	string	true	"Trip ID"
//	@Param		expenseID	path	string	true	"Expense ID"
//	@Success	204
//	@Router		/api/v1/trips/{tripID}/expenses/{expenseID} [delete]
func (h *Handler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	tripID, id, ok := parseTripChild(w, r, "expenseID")
	if !ok {
		return
	}
	deleted, ok := h.visibleExpense(w, r, tripID, id)
	if !ok {
		return
	}
	images, err := h.expenses.Images(r.Context(), id)
	if err != nil {
		render.Error(w, r, err, "List expense images")
		return
	}
	if err := h.expenses.Delete(r.Context(), tripID, id); err != nil {
		renderRepoError(w, r, err, "Delete expense")
		return
	}
	ids := make([]uuid.UUID, len(images))
	for i, img := range images {
		ids[i] = img.ID
	}
	h.removeImageFiles(ids)
	h.recordExpense(r, tripFrom(r), activity.ExpenseDeleted, &deleted, nil)
	render.NoContent(w, r)
}

// GetBalances handles GET /api/v1/trips/{tripID}/balances
//
//	@Summary	Balances of the participants and payments to settle them
//	@Tags		expenses
//	@Produce	json
//	@Param		tripID	path		string	true	"Trip ID"
//	@Success	200		{object}	expense.Balances
//	@Router		/api/v1/trips/{tripID}/balances [get]
func (h *Handler) GetBalances(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	t, err := h.trips.Get(r.Context(), tripID)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	// Personal expenses net to zero and stay out of the shared figures.
	list, err := h.expenses.List(r.Context(), tripID, expense.Shared)
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}
	render.JSON(w, r, expense.ComputeBalances(participantIDs(t), list, t.Currency))
}

// visibleExpense returns an expense the request may see (an expense the
// participant is not part of answers 404, as if it did not exist).
func (h *Handler) visibleExpense(w http.ResponseWriter, r *http.Request, tripID, id uuid.UUID) (expense.Expense, bool) {
	e, err := h.expenses.Get(r.Context(), tripID, id)
	if err == nil && !(expense.Visibility{Viewer: accessFrom(r).Me}).Visible(e) {
		err = expense.ErrNotFound
	}
	if err != nil {
		renderRepoError(w, r, err, "Get expense")
		return expense.Expense{}, false
	}
	return e, true
}

// imageAccess checks that the request may see the expense an image belongs to.
func (h *Handler) imageAccess(w http.ResponseWriter, r *http.Request, id uuid.UUID) bool {
	_, _, ok := h.imageExpense(w, r, id)
	return ok
}

// imageExpense returns the trip and the expense of an image the request may see.
func (h *Handler) imageExpense(w http.ResponseWriter, r *http.Request, id uuid.UUID) (trip.Trip, expense.Expense, bool) {
	tripID, expenseID, err := h.expenses.ImageTrip(r.Context(), id)
	if err != nil {
		renderRepoError(w, r, err, "Get image")
		return trip.Trip{}, expense.Expense{}, false
	}
	t, err := h.trips.Get(r.Context(), tripID)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return trip.Trip{}, expense.Expense{}, false
	}
	a := accessFor(sessionFrom(r), t)
	if !a.Allowed() {
		render.NotFound(w, r, expense.ErrNotFound)
		return trip.Trip{}, expense.Expense{}, false
	}
	e, err := h.expenses.Get(r.Context(), tripID, expenseID)
	if err == nil && !(expense.Visibility{Viewer: a.Me}).Visible(e) {
		err = expense.ErrNotFound
	}
	if err != nil {
		renderRepoError(w, r, err, "Get expense")
		return trip.Trip{}, expense.Expense{}, false
	}
	return t, e, true
}

func participantIDs(t trip.Trip) []uuid.UUID {
	ids := make([]uuid.UUID, len(t.Participants))
	for i, p := range t.Participants {
		ids[i] = p.ID
	}
	return ids
}

// UploadImages handles POST /api/v1/trips/{tripID}/expenses/{expenseID}/images
//
//	@Summary	Attach pictures or PDF documents to an expense (multipart field "files", repeatable, with an optional "kinds" label per file)
//	@Tags		images
//	@Accept		multipart/form-data
//	@Produce	json
//	@Param		tripID		path		string	true	"Trip ID"
//	@Param		expenseID	path		string	true	"Expense ID"
//	@Param		files		formData	file	true	"Pictures"
//	@Success	201			{array}		expense.Image
//	@Router		/api/v1/trips/{tripID}/expenses/{expenseID}/images [post]
func (h *Handler) UploadImages(w http.ResponseWriter, r *http.Request) {
	tripID, expenseID, ok := parseTripChild(w, r, "expenseID")
	if !ok {
		return
	}
	target, ok := h.visibleExpense(w, r, tripID, expenseID)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, h.maxUpload*10)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		render.BadRequest(w, r, fmt.Errorf("invalid multipart form: %w", err))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		render.BadRequest(w, r, errors.New(`no file in the "files" field`))
		return
	}

	// Labels come in the same order as the files ("kinds" repeated), each optional.
	kinds := r.MultipartForm.Value["kinds"]

	saved := []expense.Image{}
	// All the files or none: the ones already stored go when another is refused.
	defer func() {
		if len(saved) == len(files) {
			return
		}
		ctx := context.WithoutCancel(r.Context())
		for _, img := range saved {
			if err := h.expenses.DeleteImage(ctx, img.ID); err != nil {
				zap.L().Error("Could not remove an attachment", zap.String("id", img.ID.String()), zap.Error(err))
				continue
			}
			h.removeImageFiles([]uuid.UUID{img.ID})
		}
	}()
	for i, header := range files {
		if header.Size > h.maxUpload {
			render.BadRequest(w, r, fmt.Errorf("%s is larger than %d MB", header.Filename, h.maxUpload>>20))
			return
		}
		kind := expense.AttachmentNone
		if i < len(kinds) {
			kind = expense.AttachmentKind(kinds[i])
		}
		if !expense.ValidAttachmentKind(kind) {
			render.BadRequest(w, r, fmt.Errorf("unknown attachment kind %q", kind))
			return
		}
		img, err := h.storeImage(r, expenseID, header.Filename, kind, func() (io.ReadCloser, error) { return header.Open() })
		if err != nil {
			render.BadRequest(w, r, err)
			return
		}
		saved = append(saved, img)
	}
	names := make([]string, len(saved))
	for i, img := range saved {
		names[i] = img.Filename
	}
	h.recordAttachments(r, tripFrom(r), activity.AttachmentAdded, target, names)
	render.Created(w, r, saved)
}

// storeImage sniffs, writes and records one uploaded picture or PDF document.
func (h *Handler) storeImage(r *http.Request, expenseID uuid.UUID, filename string, kind expense.AttachmentKind, open func() (io.ReadCloser, error)) (expense.Image, error) {
	src, err := open()
	if err != nil {
		return expense.Image{}, err
	}
	defer src.Close()

	head := make([]byte, 512)
	n, _ := io.ReadFull(src, head)
	contentType := http.DetectContentType(head[:n])
	if !strings.HasPrefix(contentType, "image/") && contentType != "application/pdf" {
		// HEIC pictures from iPhones are not recognized by DetectContentType.
		ext := strings.ToLower(filepath.Ext(filename))
		if ext != ".heic" && ext != ".heif" {
			return expense.Image{}, fmt.Errorf("%s is neither a picture nor a PDF", filename)
		}
		contentType = "image/" + strings.TrimPrefix(ext, ".")
	}

	filename = filepath.Base(filename)
	if filepath.Ext(filename) == "" {
		filename += archive.ExtensionFor(contentType)
	}
	img := expense.Image{ID: uuid.New(), ExpenseID: expenseID, Filename: filename, ContentType: contentType, Kind: kind}
	dst, err := os.Create(h.imagePath(img.ID))
	if err != nil {
		return expense.Image{}, err
	}
	written, err := dst.Write(head[:n])
	if err == nil {
		var rest int64
		rest, err = io.Copy(dst, src)
		img.Size = int64(written) + rest
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		h.removeImageFiles([]uuid.UUID{img.ID})
		return expense.Image{}, err
	}

	img, err = h.expenses.AddImage(r.Context(), img)
	if err != nil {
		h.removeImageFiles([]uuid.UUID{img.ID})
		return expense.Image{}, err
	}
	return img, nil
}

// GetImage handles GET /api/v1/images/{imageID}
//
//	@Summary	Download a picture
//	@Tags		images
//	@Produce	image/*
//	@Param		imageID	path	string	true	"Image ID"
//	@Success	200
//	@Router		/api/v1/images/{imageID} [get]
func (h *Handler) GetImage(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "imageID")
	if !ok || !h.imageAccess(w, r, id) {
		return
	}
	img, err := h.expenses.GetImage(r.Context(), id)
	if err != nil {
		renderRepoError(w, r, err, "Get image")
		return
	}
	file, err := os.Open(h.imagePath(id))
	if err != nil {
		render.NotFound(w, r, errors.New("image file is missing"))
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", img.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", img.Filename))
	http.ServeContent(w, r, img.Filename, img.CreatedAt, file)
}

// UpdateImage handles PUT /api/v1/images/{imageID}
//
//	@Summary	Change the label of an attachment
//	@Tags		images
//	@Accept		json
//	@Produce	json
//	@Param		imageID	path		string	true	"Image ID"
//	@Param		body	body		object	true	"{\"kind\": \"receipt|ticket|photo|other|\"}"
//	@Success	200		{object}	expense.Image
//	@Router		/api/v1/images/{imageID} [put]
func (h *Handler) UpdateImage(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "imageID")
	if !ok || !h.imageAccess(w, r, id) {
		return
	}
	var in struct {
		Kind expense.AttachmentKind `json:"kind"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if !expense.ValidAttachmentKind(in.Kind) {
		render.BadRequest(w, r, fmt.Errorf("unknown attachment kind %q", in.Kind))
		return
	}
	img, err := h.expenses.SetImageKind(r.Context(), id, in.Kind)
	if err != nil {
		renderRepoError(w, r, err, "Update image")
		return
	}
	render.JSON(w, r, img)
}

// DeleteImage handles DELETE /api/v1/images/{imageID}
//
//	@Summary	Delete a picture
//	@Tags		images
//	@Param		imageID	path	string	true	"Image ID"
//	@Success	204
//	@Router		/api/v1/images/{imageID} [delete]
func (h *Handler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "imageID")
	if !ok {
		return
	}
	t, target, ok := h.imageExpense(w, r, id)
	if !ok {
		return
	}
	img, err := h.expenses.GetImage(r.Context(), id)
	if err != nil {
		renderRepoError(w, r, err, "Get image")
		return
	}
	if err := h.expenses.DeleteImage(r.Context(), id); err != nil {
		renderRepoError(w, r, err, "Delete image")
		return
	}
	h.removeImageFiles([]uuid.UUID{id})
	h.recordAttachments(r, t, activity.AttachmentRemoved, target, []string{img.Filename})
	render.NoContent(w, r)
}

// GetRate handles GET /api/v1/rates?from=JPY&to=EUR&at=2026-10-25T14:30:00+09:00
//
//	@Summary		Exchange rate at a date and time
//	@Description	Live rate for recent moments (cached per hour), otherwise the cached hourly rate or the daily reference rate. "at" defaults to now.
//	@Tags			rates
//	@Produce		json
//	@Param			from	query		string	true	"Base currency"
//	@Param			to		query		string	true	"Quote currency"
//	@Param			at		query		string	false	"RFC 3339 date-time, or YYYY-MM-DD when the time is unknown"
//	@Success		200		{object}	rates.Rate
//	@Failure		502		{object}	render.ErrorResponse
//	@Router			/api/v1/rates [get]
func (h *Handler) GetRate(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := money.Normalize(q.Get("from")), money.Normalize(q.Get("to"))
	if !money.Valid(from) || !money.Valid(to) {
		render.BadRequest(w, r, errors.New("from and to must be ISO 4217 codes"))
		return
	}
	at := time.Now()
	if raw := q.Get("at"); raw != "" {
		// Same rules as expense dates: a day alone when the time is unknown.
		var err error
		if _, at, err = expense.ParseDate(raw, time.Now()); err != nil {
			render.BadRequest(w, r, err)
			return
		}
	}
	rate, err := h.rates.Get(r.Context(), from, to, at)
	if err != nil {
		render.BadGateway(w, r, err)
		return
	}
	render.JSON(w, r, rate)
}
