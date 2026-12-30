package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/app"
	"go.uber.org/zap"
)

// componentHealth is the public, sanitized status of a single dependency.
type componentHealth struct {
	Status string `json:"status"` // "ok" or "down"
}

// healthResponse is the public payload, stable enough to be consumed by an uptime monitor.
type healthResponse struct {
	Status        string                     `json:"status"`
	Version       string                     `json:"version,omitempty"`
	BuildDate     string                     `json:"buildDate,omitempty"`
	UptimeSeconds int64                      `json:"uptimeSeconds"`
	Timestamp     string                     `json:"timestamp"`
	Components    map[string]componentHealth `json:"components"`
}

// Health handles GET/HEAD /health
//
//	@Summary		Health check
//	@Description	Public health endpoint. Returns 200 while the database answers, 503 otherwise.
//	@Tags			health
//	@Produce		json
//	@Success		200	{object}	healthResponse	"Service is healthy"
//	@Failure		503	{object}	healthResponse	"Database unreachable"
//	@Router			/health [get]
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:        "ok",
		Version:       app.Version(),
		BuildDate:     app.BuildDate(),
		UptimeSeconds: int64(app.Uptime().Seconds()),
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
		Components:    map[string]componentHealth{"database": {Status: "ok"}},
	}
	status := http.StatusOK
	if err := h.db.PingContext(ctx); err != nil {
		resp.Status = "down"
		resp.Components["database"] = componentHealth{Status: "down"}
		status = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if r.Method == http.MethodHead {
		return
	}
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		zap.L().Error("Failed to encode health response", zap.Error(err))
	}
}
