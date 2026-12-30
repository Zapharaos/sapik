package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Zapharaos/go-spit"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/export"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"go.uber.org/zap"
)

// ExportTrip handles GET /api/v1/trips/{tripID}/export
//
// The Excel workbook holds the expenses, the balances and the reimbursements;
// the CSV file holds the expenses. Like in the app, it only lists the expenses
// the participant exporting paid or shares.
//
//	@Summary	Export a trip to Excel or CSV
//	@Tags		trips
//	@Produce	application/octet-stream
//	@Param		tripID	path	string	true	"Trip ID"
//	@Param		format	query	string	false	"xlsx (default) or csv"
//	@Param		lang	query	string	false	"fr (default) or en"
//	@Success	200
//	@Router		/api/v1/trips/{tripID}/export [get]
func (h *Handler) ExportTrip(w http.ResponseWriter, r *http.Request) {
	tripID, ok := ParseParamUUID(w, r, "tripID")
	if !ok {
		return
	}
	format := export.Format(r.URL.Query().Get("format"))
	if format == "" {
		format = export.FormatXLSX
	}
	if format != export.FormatXLSX && format != export.FormatCSV {
		render.BadRequest(w, r, errors.New("format must be xlsx or csv"))
		return
	}

	t, err := h.trips.Get(r.Context(), tripID)
	if err != nil {
		renderRepoError(w, r, err, "Get trip")
		return
	}
	expenses, err := h.expenses.List(r.Context(), tripID, expense.Visibility{Viewer: accessFrom(r).Me})
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}
	shared, err := h.expenses.List(r.Context(), tripID, expense.Shared)
	if err != nil {
		render.Error(w, r, err, "List expenses")
		return
	}

	data := export.Trip{
		Trip:     t,
		Expenses: expenses,
		Balances: expense.ComputeBalances(participantIDs(t), shared, t.Currency),
		BrandName: func(key string) string {
			b, err := h.brands.Get(r.Context(), key)
			if err != nil {
				return ""
			}
			return b.Name
		},
		ExportedAt: time.Now(),
	}

	start := time.Now()
	result, err := export.Write(data, format, export.LabelsFor(r.URL.Query().Get("lang")))
	if err != nil {
		render.Error(w, r, err, "Generate export file")
		return
	}
	defer func() { _ = result.RemoveFile() }()
	zap.L().Info("Trip exported", zap.String("tripID", tripID.String()), zap.String("format", string(format)),
		zap.Int("expenses", len(expenses)), zap.Duration("duration", time.Since(start)))

	name := spit.SanitizeFilename("sapik-"+t.Name) + "." + string(format)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(name))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, result.Filepath)
}
