package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// audit adds an event to the audit trail, by the signed-in account unless
// told otherwise. A failure is logged: the action itself is done.
func (h *Handler) audit(r *http.Request, e auth.AuditEvent) {
	if u := userFrom(r); u != nil && e.Actor == "" {
		e.Actor = u.Email
	}
	e.IP, e.UserAgent = clientIP(r), r.UserAgent()
	if len(e.UserAgent) > 300 {
		e.UserAgent = e.UserAgent[:300]
	}
	if err := h.auth.RecordAudit(context.WithoutCancel(r.Context()), e); err != nil {
		zap.L().Error("Could not record audit event", zap.String("event", e.Event), zap.Error(err))
	}
}

// ListAudit handles GET /api/v1/admin/audit
//
//	@Summary	Audit trail, most recent first (administrators only)
//	@Tags		admin
//	@Produce	json
//	@Param		before	query	int		false	"Events older than this one"
//	@Param		event	query	string	false	"Only this kind of event"
//	@Param		search	query	string	false	"Part of an email, a target or an address"
//	@Success	200		{array}	auth.AuditEvent
//	@Router		/api/v1/admin/audit [get]
func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := auth.AuditFilter{Event: q.Get("event"), Search: q.Get("search")}
	if v := q.Get("before"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			render.BadRequest(w, r, errors.New("before must be an event id"))
			return
		}
		f.Before = id
	}
	list, err := h.auth.ListAudit(r.Context(), f)
	if err != nil {
		render.Error(w, r, err, "List audit events")
		return
	}
	render.JSON(w, r, list)
}

// accessInput only changes the fields sent: the page of the administrator may be out of date.
type accessInput struct {
	Admin    *bool `json:"admin"`
	Disabled *bool `json:"disabled"`
}

func adminEvent(admin bool) string {
	if admin {
		return "admin-granted"
	}
	return "admin-removed"
}

// UpdateUser handles PUT /api/v1/admin/users/{userID}
//
//	@Summary		Change what an account may do (administrators only)
//	@Description	Disabling an account signs it out everywhere; its trips are kept.
//	@Tags			admin
//	@Accept			json
//	@Produce		json
//	@Param			userID	path		string		true	"User ID"
//	@Param			body	body		accessInput	true	"Administrator, disabled (only what changes)"
//	@Success		200		{object}	auth.User
//	@Failure		409		{object}	render.ErrorResponse	"No administrator would be left"
//	@Router			/api/v1/admin/users/{userID} [put]
func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	before, ok := h.adminTarget(w, r)
	if !ok {
		return
	}
	var in accessInput
	if !decodeJSON(w, r, &in) {
		return
	}
	u, err := h.auth.SetAccess(r.Context(), before.ID, in.Admin, in.Disabled)
	if errors.Is(err, auth.ErrLastAdmin) {
		render.Conflict(w, r, err)
		return
	}
	if err != nil {
		render.Error(w, r, err, "Update account")
		return
	}
	if u.Admin != before.Admin {
		h.audit(r, auth.AuditEvent{Event: adminEvent(u.Admin), Target: u.Email})
	}
	if u.Disabled != before.Disabled {
		event := "account-enabled"
		if u.Disabled {
			event = "account-disabled"
		}
		h.audit(r, auth.AuditEvent{Event: event, Target: u.Email})
	}
	render.JSON(w, r, u)
}

// ResetTwoFactor handles DELETE /api/v1/admin/users/{userID}/2fa
//
//	@Summary	Turn off the two-factor authentication of someone who lost their device (administrators only)
//	@Tags		admin
//	@Param		userID	path	string	true	"User ID"
//	@Success	204
//	@Router		/api/v1/admin/users/{userID}/2fa [delete]
func (h *Handler) ResetTwoFactor(w http.ResponseWriter, r *http.Request) {
	u, ok := h.adminTarget(w, r)
	if !ok {
		return
	}
	if err := h.auth.DisableTwoFactor(r.Context(), u.ID); err != nil {
		render.Error(w, r, err, "Disable two-factor authentication")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "two-factor-disabled", Target: u.Email})
	render.NoContent(w, r)
}

// adminTarget loads the account of the URL, answering when there is none.
func (h *Handler) adminTarget(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	id, ok := ParseParamUUID(w, r, "userID")
	if !ok {
		return auth.User{}, false
	}
	u, err := h.auth.GetUser(r.Context(), id)
	if errors.Is(err, auth.ErrNotFound) {
		render.NotFound(w, r, err)
		return u, false
	}
	if err != nil {
		render.Error(w, r, err, "Get account")
		return u, false
	}
	return u, true
}

// SSOInfo is what the sign-in page shows of the identity provider.
type SSOInfo struct {
	Name    string `json:"name"`
	IconURL string `json:"iconUrl"`
}

// AuthConfigResponse tells how to sign in.
type AuthConfigResponse struct {
	// SSO is null when there is no identity provider.
	SSO *SSOInfo `json:"sso"`
}

// AuthConfig handles GET /api/v1/auth/config
//
//	@Summary	How to sign in
//	@Tags		auth
//	@Produce	json
//	@Success	200	{object}	AuthConfigResponse
//	@Router		/api/v1/auth/config [get]
func (h *Handler) AuthConfig(w http.ResponseWriter, r *http.Request) {
	sso, _, err := h.auth.SSOSettings(r.Context())
	if err != nil {
		render.Error(w, r, err, "Get SSO settings")
		return
	}
	var resp AuthConfigResponse
	if sso.Enabled {
		resp.SSO = &SSOInfo{Name: sso.Name, IconURL: sso.IconURL}
	}
	render.JSON(w, r, resp)
}

// SettingsResponse holds the settings of the administrators. The client secret is never returned.
type SettingsResponse struct {
	auth.SignupSettings
	SSO             auth.SSOSettings `json:"sso"`
	ClientSecretSet bool             `json:"clientSecretSet"`
	// RedirectURL is the address to allow at the provider.
	RedirectURL string `json:"redirectUrl"`
}

// GetSettings handles GET /api/v1/admin/settings
//
//	@Summary	Sign-up and single sign-on settings (administrators only)
//	@Tags		admin
//	@Produce	json
//	@Success	200	{object}	SettingsResponse
//	@Router		/api/v1/admin/settings [get]
func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	signup, err := h.auth.SignupSettings(r.Context())
	if err != nil {
		render.Error(w, r, err, "Get sign-up settings")
		return
	}
	sso, secretSet, err := h.auth.SSOSettings(r.Context())
	if err != nil {
		render.Error(w, r, err, "Get SSO settings")
		return
	}
	render.JSON(w, r, SettingsResponse{SignupSettings: signup, SSO: sso, ClientSecretSet: secretSet, RedirectURL: ssoRedirectURL()})
}

// UpdateSignupSettings handles PUT /api/v1/admin/settings/signup
//
//	@Summary	Open or close the sign-ups, by invitation and by SSO (administrators only)
//	@Tags		admin
//	@Accept		json
//	@Produce	json
//	@Param		body	body		auth.SignupSettings	true	"Settings"
//	@Success	200		{object}	SettingsResponse
//	@Router		/api/v1/admin/settings/signup [put]
func (h *Handler) UpdateSignupSettings(w http.ResponseWriter, r *http.Request) {
	var in auth.SignupSettings
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.auth.SetSignupSettings(r.Context(), in); err != nil {
		render.Error(w, r, err, "Save sign-up settings")
		return
	}
	onOff := map[bool]string{true: "on", false: "off"}
	h.audit(r, auth.AuditEvent{Event: "signup-settings", Target: "invitations: " + onOff[in.Signup] + ", SSO: " + onOff[in.SSOSignup]})
	h.GetSettings(w, r)
}

type ssoSettingsInput struct {
	auth.SSOSettings
	// ClientSecret replaces the stored one, which is kept when empty unless the issuer changes.
	ClientSecret string `json:"clientSecret"`
}

// UpdateSSOSettings handles PUT /api/v1/admin/settings/sso
//
//	@Summary		Set the identity provider (administrators only)
//	@Description	Applies to the next sign-in. An enabled provider must answer.
//	@Tags			admin
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ssoSettingsInput	true	"Provider"
//	@Success		200		{object}	SettingsResponse
//	@Failure		400		{object}	render.ErrorResponse
//	@Failure		503		{object}	render.ErrorResponse	"No encryption key on the server"
//	@Router			/api/v1/admin/settings/sso [put]
func (h *Handler) UpdateSSOSettings(w http.ResponseWriter, r *http.Request) {
	var in ssoSettingsInput
	if !decodeJSON(w, r, &in) {
		return
	}
	err := h.auth.SetSSOSettings(r.Context(), in.SSOSettings, in.ClientSecret)
	switch {
	case errors.Is(err, auth.ErrSettingsInvalid):
		render.BadRequest(w, r, err)
	case errors.Is(err, auth.ErrNoKey):
		render.JSONStatus(w, r, http.StatusServiceUnavailable, render.ErrorResponse{Title: "Service Unavailable", Message: err.Error()})
	case err != nil:
		render.Error(w, r, err, "Save SSO settings")
	default:
		h.audit(r, auth.AuditEvent{Event: "sso-settings", Target: in.Issuer})
		h.GetSettings(w, r)
	}
}

// auditDays is how long the audit trail is kept (auth.audit_days, 365 by default).
func auditDays() int {
	if days := viper.GetInt("auth.audit_days"); days > 0 {
		return days
	}
	return 365
}
