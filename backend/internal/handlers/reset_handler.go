package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/go-chi/chi/v5"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// ResetInput is a password link and the new password.
type ResetInput struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// resetTTL is how long a password link works (auth.reset_hours, 48 by default).
func resetTTL() time.Duration {
	hours := viper.GetInt("auth.reset_hours")
	if hours <= 0 {
		hours = 48
	}
	return time.Duration(hours) * time.Hour
}

// CreateReset handles POST /api/v1/admin/users/{userID}/reset
//
// Sapik sends no email: the administrator gives the link to the person, who
// chooses a new password with it. A new link replaces the previous one.
//
//	@Summary	Create a link to choose a new password (administrators only)
//	@Tags		admin
//	@Produce	json
//	@Param		userID	path		string	true	"User ID"
//	@Success	201		{object}	auth.Reset
//	@Router		/api/v1/admin/users/{userID}/reset [post]
func (h *Handler) CreateReset(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "userID")
	if !ok {
		return
	}
	reset, err := h.auth.CreateReset(r.Context(), id, resetTTL())
	if errors.Is(err, auth.ErrNotFound) {
		render.NotFound(w, r, err)
		return
	}
	if err != nil {
		render.Error(w, r, err, "Create password link")
		return
	}
	zap.L().Info("Password link created", zap.String("user", reset.User.Email), zap.String("by", userFrom(r).Email))
	h.audit(r, auth.AuditEvent{Event: "password-link", Target: reset.User.Email})
	render.Created(w, r, reset)
}

// CheckReset handles GET /api/v1/auth/reset/{token}
//
//	@Summary	Check a password link and tell whose account it is
//	@Tags		auth
//	@Produce	json
//	@Param		token	path		string	true	"Link token"
//	@Success	200		{object}	auth.Reset
//	@Failure	404		{object}	render.ErrorResponse
//	@Router		/api/v1/auth/reset/{token} [get]
func (h *Handler) CheckReset(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		render.TooManyRequests(w, r)
		return
	}
	reset, err := h.auth.CheckReset(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, auth.ErrResetInvalid) {
		render.NotFound(w, r, err)
		return
	}
	if err != nil {
		render.Error(w, r, err, "Check password link")
		return
	}
	render.JSON(w, r, reset)
}

// ResetPassword handles POST /api/v1/auth/reset
//
// Sets the new password, signs the account out of every device, then signs
// it in here (after its second factor, if any).
//
//	@Summary	Choose a new password with a password link
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		ResetInput	true	"Link and password"
//	@Success	200		{object}	MeResponse
//	@Failure	400		{object}	render.ErrorResponse
//	@Router		/api/v1/auth/reset [post]
func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		render.TooManyRequests(w, r)
		return
	}
	var in ResetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	u, err := h.auth.ResetPassword(r.Context(), strings.TrimSpace(in.Token), in.Password)
	switch {
	case errors.Is(err, auth.ErrResetInvalid):
		render.BadRequest(w, r, err)
		return
	case err != nil && strings.HasPrefix(err.Error(), "password"):
		render.BadRequest(w, r, err)
		return
	case err != nil:
		render.Error(w, r, err, "Reset password")
		return
	}
	zap.L().Info("Password reset", zap.String("user", u.Email))
	h.audit(r, auth.AuditEvent{Event: "password-reset", Actor: u.Email})
	h.passwordAccepted(w, r, u)
}

// PasswordLink creates a password link for the account of an email and
// returns it, for the command line (when the administrator is the one who forgot).
func (h *Handler) PasswordLink(ctx context.Context, email string) (string, error) {
	u, err := h.auth.UserByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	reset, err := h.auth.CreateReset(ctx, u.ID, resetTTL())
	if err != nil {
		return "", err
	}
	h.auditCommand(ctx, "password-link", u)
	return strings.TrimRight(viper.GetString("auth.public_url"), "/") + "/reset/" + reset.Token, nil
}

// DisableTwoFactorOf turns off the two-factor authentication of the account of
// an email, for the command line (an administrator who lost their device).
func (h *Handler) DisableTwoFactorOf(ctx context.Context, email string) error {
	u, err := h.auth.UserByEmail(ctx, email)
	if err != nil {
		return err
	}
	if err := h.auth.DisableTwoFactor(ctx, u.ID); err != nil {
		return err
	}
	h.auditCommand(ctx, "two-factor-disabled", u)
	return nil
}

// auditCommand records what was done from the command line of the server.
func (h *Handler) auditCommand(ctx context.Context, event string, u auth.User) {
	if err := h.auth.RecordAudit(ctx, auth.AuditEvent{Event: event, Actor: "command line", Target: u.Email}); err != nil {
		zap.L().Error("Could not record audit event", zap.String("event", event), zap.Error(err))
	}
}
