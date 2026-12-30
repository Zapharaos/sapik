package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/activity"
	"github.com/Zapharaos/sapik-backend/internal/archive"
	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/brand"
	"github.com/Zapharaos/sapik-backend/internal/budget"
	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type Handler struct {
	db       *sql.DB
	trips    *trip.Repository
	expenses *expense.Repository
	rates    *rates.Service
	brands   *brand.Service
	auth     *auth.Store
	tricount *archive.Tricount
	activity *activity.Repository
	budgets  *budget.Repository
	// loginLimiter slows down password guessing, tokenLimiter token guessing.
	loginLimiter *auth.Limiter
	// accountLimiter bounds the sign-ins tried on an account from everywhere:
	// high enough for one address, stopped by loginLimiter, not to lock its owner out.
	accountLimiter *auth.Limiter
	tokenLimiter   *auth.Limiter
	// codeLimiter bounds the two-factor codes tried on an account.
	codeLimiter *auth.Limiter
	// challenges are the accounts waiting for their second factor, ssoFlows
	// the sign-ins under way at the identity provider.
	challenges *auth.Pending[uuid.UUID]
	ssoFlows   *auth.Pending[ssoFlow]
	// tripLocks holds a *sync.RWMutex per trip, see tripLock.
	tripLocks  sync.Map
	uploadsDir string
	maxUpload  int64
	// maxImport bounds the backup file of an import.
	maxImport int64
}

// NewHandler creates a new handler wrapping the repositories and the rate service.
func NewHandler(db *sql.DB) (*Handler, error) {
	uploadsDir := viper.GetString("storage.uploads")
	if uploadsDir == "" {
		uploadsDir = "data/uploads"
	}
	if err := os.MkdirAll(uploadsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create uploads directory: %w", err)
	}

	maxUploadMB := viper.GetInt64("storage.max_upload_size_mb")
	if maxUploadMB <= 0 {
		maxUploadMB = 15
	}

	maxImportMB := viper.GetInt64("storage.max_import_size_mb")
	if maxImportMB <= 0 {
		maxImportMB = 500
	}

	brands, err := brand.NewService(db, uploadsDir)
	if err != nil {
		return nil, err
	}

	sessionDays := viper.GetInt("auth.session_days")
	if sessionDays <= 0 {
		sessionDays = 180
	}

	store := auth.NewStore(db, time.Duration(sessionDays)*24*time.Hour)
	if store.Cipher, err = auth.NewCipher(viper.GetString("auth.encryption_key")); err != nil {
		return nil, err
	}

	return &Handler{
		db:             db,
		trips:          trip.NewRepository(db),
		expenses:       expense.NewRepository(db),
		rates:          rates.NewService(db),
		brands:         brands,
		auth:           store,
		tricount:       archive.NewTricount(),
		activity:       activity.NewRepository(db),
		budgets:        budget.NewRepository(db),
		loginLimiter:   auth.NewLimiter(10, 15*time.Minute),
		accountLimiter: auth.NewLimiter(100, 15*time.Minute),
		tokenLimiter:   auth.NewLimiter(30, 15*time.Minute),
		codeLimiter:    auth.NewLimiter(10, 15*time.Minute),
		challenges:     auth.NewPending[uuid.UUID](5 * time.Minute),
		ssoFlows:       auth.NewPending[ssoFlow](10 * time.Minute),
		uploadsDir:     uploadsDir,
		maxUpload:      maxUploadMB << 20,
		maxImport:      maxImportMB << 20,
	}, nil
}

// maxJSON bounds a JSON request body: files are sent as multipart forms.
const maxJSON = 1 << 20

// decodeJSON decodes a JSON request body, answering 400 on failure.
func decodeJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON)).Decode(out); err != nil {
		render.BadRequest(w, r, fmt.Errorf("invalid JSON body: %w", err))
		return false
	}
	return true
}

// renderRepoError maps repository errors to HTTP responses.
func renderRepoError(w http.ResponseWriter, r *http.Request, err error, message string) {
	switch {
	case errors.Is(err, trip.ErrNotFound), errors.Is(err, expense.ErrNotFound), errors.Is(err, brand.ErrNotFound):
		render.NotFound(w, r, err)
	case errors.Is(err, trip.ErrInUse), errors.Is(err, trip.ErrClaimed), errors.Is(err, brand.ErrBuiltin):
		render.Conflict(w, r, err)
	default:
		render.Error(w, r, err, message)
	}
}

// imagePath is where the file of an image is stored.
func (h *Handler) imagePath(id uuid.UUID) string {
	return filepath.Join(h.uploadsDir, id.String())
}

// removeImageFiles deletes image files, logging (not failing) on errors.
func (h *Handler) removeImageFiles(ids []uuid.UUID) {
	for _, id := range ids {
		if err := os.Remove(h.imagePath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			zap.L().Warn("Failed to remove image file", zap.String("id", id.String()), zap.Error(err))
		}
	}
}
