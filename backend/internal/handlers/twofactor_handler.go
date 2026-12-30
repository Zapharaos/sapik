package handlers

import (
	"errors"
	"net/http"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
)

type secondFactorInput struct {
	// Challenge is the one answered by the first step.
	Challenge string `json:"challenge"`
	Code      string `json:"code"`
}

// LoginSecondFactor handles POST /api/v1/auth/login/2fa
//
//	@Summary		Finish signing in with a code
//	@Description	The code comes from the authenticator app, or is a recovery code. Each works once.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		secondFactorInput	true	"Challenge of the first step and code"
//	@Success		200		{object}	MeResponse
//	@Failure		400		{object}	render.ErrorResponse	"Wrong code"
//	@Failure		401		{object}	render.ErrorResponse	"The first step must be done again"
//	@Failure		429		{object}	render.ErrorResponse
//	@Router			/api/v1/auth/login/2fa [post]
func (h *Handler) LoginSecondFactor(w http.ResponseWriter, r *http.Request) {
	var in secondFactorInput
	if !decodeJSON(w, r, &in) {
		return
	}
	id, ok := h.challenges.Get(in.Challenge)
	if !ok {
		render.JSONStatus(w, r, http.StatusUnauthorized, render.ErrorResponse{Title: "Unauthorized", Message: "sign in again"})
		return
	}
	u, err := h.auth.GetUser(r.Context(), id)
	if err != nil {
		render.Error(w, r, err, "Get account")
		return
	}
	if !h.checkCode(w, r, u, in.Code) {
		return
	}
	h.challenges.Take(in.Challenge)
	// Again: a recovery code may have been used.
	if u, err = h.auth.GetUser(r.Context(), id); err != nil {
		render.Error(w, r, err, "Get account")
		return
	}
	h.signIn(w, r, u, http.StatusOK)
}

// checkCode checks the second factor of an account, answering when it is refused.
func (h *Handler) checkCode(w http.ResponseWriter, r *http.Request, u auth.User, code string) bool {
	if !h.codeLimiter.Allow(u.ID.String()) {
		render.TooManyRequests(w, r)
		return false
	}
	err := h.auth.CheckSecondFactor(r.Context(), u.ID, code)
	if errors.Is(err, auth.ErrCodeInvalid) {
		h.audit(r, auth.AuditEvent{Event: "two-factor-code", Actor: u.Email, Failed: true})
	}
	return !renderTwoFactorError(w, r, err)
}

// renderTwoFactorError answers an error of the two-factor authentication (false for none).
func renderTwoFactorError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, auth.ErrCodeInvalid):
		render.BadRequest(w, r, err)
	case errors.Is(err, auth.ErrTwoFactorEnabled), errors.Is(err, auth.ErrTwoFactorNotStarted):
		render.Conflict(w, r, err)
	case errors.Is(err, auth.ErrNoKey):
		render.JSONStatus(w, r, http.StatusServiceUnavailable, render.ErrorResponse{Title: "Service Unavailable", Message: err.Error()})
	default:
		render.Error(w, r, err, "Two-factor authentication")
	}
	return true
}

// checkOwnPassword asks the signed-in account for its password again before a
// change to its security, answering when it is wrong.
func (h *Handler) checkOwnPassword(w http.ResponseWriter, r *http.Request, password string) bool {
	u := userFrom(r)
	if !h.loginLimiter.Allow("email:" + u.Email) {
		render.TooManyRequests(w, r)
		return false
	}
	err := h.auth.CheckPassword(r.Context(), u.ID, password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		render.JSONStatus(w, r, http.StatusUnauthorized, render.ErrorResponse{Title: "Unauthorized", Message: "wrong password"})
		return false
	}
	if err != nil {
		render.Error(w, r, err, "Check password")
		return false
	}
	return true
}

type currentPasswordInput struct {
	Password string `json:"password"`
}

// BeginTwoFactor handles POST /api/v1/auth/2fa/setup
//
//	@Summary	Get a secret to add to an authenticator app (unused until confirmed)
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		currentPasswordInput	true	"Current password"
//	@Success	200		{object}	auth.TwoFactorSetup
//	@Failure	401		{object}	render.ErrorResponse	"Wrong password"
//	@Failure	409		{object}	render.ErrorResponse	"Already enabled"
//	@Failure	503		{object}	render.ErrorResponse	"No encryption key on the server"
//	@Router		/api/v1/auth/2fa/setup [post]
func (h *Handler) BeginTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in currentPasswordInput
	if !decodeJSON(w, r, &in) || !h.checkOwnPassword(w, r, in.Password) {
		return
	}
	setup, err := h.auth.BeginTwoFactor(r.Context(), *userFrom(r))
	if renderTwoFactorError(w, r, err) {
		return
	}
	render.JSON(w, r, setup)
}

type codeInput struct {
	Code string `json:"code"`
}

// RecoveryCodesResponse holds the recovery codes, shown once.
type RecoveryCodesResponse struct {
	Codes []string `json:"codes"`
}

// EnableTwoFactor handles POST /api/v1/auth/2fa/enable
//
//	@Summary	Turn two-factor authentication on with a first code of the app
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		codeInput	true	"Code"
//	@Success	200		{object}	RecoveryCodesResponse
//	@Failure	400		{object}	render.ErrorResponse	"Wrong code"
//	@Router		/api/v1/auth/2fa/enable [post]
func (h *Handler) EnableTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in codeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	if !h.codeLimiter.Allow(u.ID.String()) {
		render.TooManyRequests(w, r)
		return
	}
	codes, err := h.auth.EnableTwoFactor(r.Context(), u.ID, in.Code)
	if renderTwoFactorError(w, r, err) {
		return
	}
	h.audit(r, auth.AuditEvent{Event: "two-factor-enabled"})
	render.JSON(w, r, RecoveryCodesResponse{Codes: codes})
}

// DisableTwoFactor handles POST /api/v1/auth/2fa/disable
//
//	@Summary	Turn two-factor authentication off
//	@Tags		auth
//	@Accept		json
//	@Param		body	body	codeInput	true	"Code of the app, or recovery code"
//	@Success	204
//	@Failure	400	{object}	render.ErrorResponse	"Wrong code"
//	@Router		/api/v1/auth/2fa/disable [post]
func (h *Handler) DisableTwoFactor(w http.ResponseWriter, r *http.Request) {
	var in codeInput
	if !decodeJSON(w, r, &in) || !h.checkCode(w, r, *userFrom(r), in.Code) {
		return
	}
	if err := h.auth.DisableTwoFactor(r.Context(), userFrom(r).ID); err != nil {
		render.Error(w, r, err, "Disable two-factor authentication")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "two-factor-disabled"})
	render.NoContent(w, r)
}

// RenewRecoveryCodes handles POST /api/v1/auth/2fa/recovery-codes
//
//	@Summary	Replace the recovery codes
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		codeInput	true	"Code of the app, or recovery code"
//	@Success	200		{object}	RecoveryCodesResponse
//	@Failure	400		{object}	render.ErrorResponse	"Wrong code"
//	@Router		/api/v1/auth/2fa/recovery-codes [post]
func (h *Handler) RenewRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var in codeInput
	if !decodeJSON(w, r, &in) || !h.checkCode(w, r, *userFrom(r), in.Code) {
		return
	}
	codes, err := h.auth.RenewRecoveryCodes(r.Context(), userFrom(r).ID)
	if err != nil {
		render.Error(w, r, err, "Renew recovery codes")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "recovery-codes-renewed"})
	render.JSON(w, r, RecoveryCodesResponse{Codes: codes})
}
