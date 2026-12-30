package handlers

import (
	"context"
	"errors"
	"github.com/Zapharaos/sapik-backend/internal/activity"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// MeResponse tells the app who is using it.
type MeResponse struct {
	// User is the signed-in account, null when signed out.
	User *auth.User `json:"user"`
	// Guest is set when the session opened participant links (without account or on top of it).
	Guest bool `json:"guest"`
	// Challenge is set, instead of signing in, when a second step is needed:
	// send it with a code to /auth/login/2fa.
	Challenge string `json:"challenge,omitempty"`
}

func meResponse(s *auth.Session) MeResponse {
	if s == nil {
		return MeResponse{}
	}
	return MeResponse{User: s.User, Guest: len(s.Participants) > 0}
}

// Bootstrap prints, while there is no account yet, a link to create the
// first one (the administrator).
func (h *Handler) Bootstrap(ctx context.Context) error {
	n, err := h.auth.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	if err := h.auth.DeleteUnusedAdminInvites(ctx); err != nil {
		return err
	}
	inv, err := h.auth.CreateInvite(ctx, nil, "", true, 7*24*time.Hour)
	if err != nil {
		return err
	}
	base := strings.TrimRight(viper.GetString("auth.public_url"), "/")
	zap.L().Warn("No account yet: create the administrator account by opening " + base + "/invite/" + inv.Token)
	return nil
}

// Me handles GET /api/v1/auth/me
//
//	@Summary	Who is using the app (no account when signed out)
//	@Tags		auth
//	@Produce	json
//	@Success	200	{object}	MeResponse
//	@Router		/api/v1/auth/me [get]
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	render.JSON(w, r, meResponse(sessionFrom(r)))
}

type loginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Login handles POST /api/v1/auth/login
//
//	@Summary	Sign in
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		loginInput	true	"Email and password"
//	@Success	200		{object}	MeResponse
//	@Failure	401		{object}	render.ErrorResponse
//	@Failure	429		{object}	render.ErrorResponse
//	@Router		/api/v1/auth/login [post]
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in loginInput
	if !decodeJSON(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !h.loginLimiter.Allow("ip:"+clientIP(r)) || !h.loginLimiter.Allow("email:"+email) {
		render.TooManyRequests(w, r)
		return
	}
	u, err := h.auth.Authenticate(r.Context(), email, in.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		// Something else typed in the field, like a password, is not kept.
		if !auth.ValidEmail(email) {
			email = ""
		}
		h.audit(r, auth.AuditEvent{Event: "login", Actor: email, Failed: true})
		render.JSONStatus(w, r, http.StatusUnauthorized, render.ErrorResponse{Title: "Unauthorized", Message: err.Error()})
		return
	}
	if err != nil {
		render.Error(w, r, err, "Authenticate")
		return
	}
	h.passwordAccepted(w, r, u)
}

// passwordAccepted signs an account in, or asks for its second factor.
func (h *Handler) passwordAccepted(w http.ResponseWriter, r *http.Request, u auth.User) {
	if u.TwoFactor && !u.Disabled {
		render.JSON(w, r, MeResponse{Challenge: h.challenges.Put(u.ID)})
		return
	}
	h.signIn(w, r, u, http.StatusOK)
}

// signIn opens a session for an account and answers who it is.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request, u auth.User, status int) {
	if u.Disabled {
		h.audit(r, auth.AuditEvent{Event: "login", Actor: u.Email, Failed: true})
		render.JSONStatus(w, r, http.StatusForbidden, render.ErrorResponse{Title: "Forbidden", Message: errDisabled.Error()})
		return
	}
	me, err := h.openSession(w, r, u)
	if err != nil {
		render.Error(w, r, err, "Open session")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "login", Actor: u.Email})
	render.JSONStatus(w, r, status, me)
}

// openSession opens a new session for an account, keeping the participant links
// the browser had opened (and making them the account's when free).
func (h *Handler) openSession(w http.ResponseWriter, r *http.Request, u auth.User) (MeResponse, error) {
	var grants []uuid.UUID
	if s := sessionFrom(r); s != nil {
		grants = s.Participants
		// A new token on every sign-in: an old one cannot be reused.
		_ = h.auth.DeleteSession(r.Context(), *s)
	}
	h.claimGrants(r.Context(), u.ID, grants)

	token, err := h.auth.NewSession(r.Context(), &u.ID, grants)
	if err != nil {
		return MeResponse{}, err
	}
	h.setSessionCookie(w, r, token)
	return MeResponse{User: &u, Guest: len(grants) > 0}, nil
}

// claimGrants links to an account the participants whose links it opened,
// when nobody else is them and the account is nobody else in that trip.
func (h *Handler) claimGrants(ctx context.Context, userID uuid.UUID, grants []uuid.UUID) {
	if len(grants) == 0 {
		return
	}
	trips, err := h.trips.ListFor(ctx, uuid.Nil, grants)
	if err != nil {
		zap.L().Warn("List trips of links", zap.Error(err))
		return
	}
	for _, t := range trips {
		if accessFor(&auth.Session{User: &auth.User{ID: userID}}, t).Me != uuid.Nil {
			continue
		}
		for _, p := range t.Participants {
			if p.UserID == nil && containsID(grants, p.ID) {
				if err := h.trips.Claim(ctx, t.ID, p.ID, userID); err != nil {
					zap.L().Warn("Claim participant", zap.Error(err))
				}
				break
			}
		}
	}
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, i := range ids {
		if i == id {
			return true
		}
	}
	return false
}

// Logout handles POST /api/v1/auth/logout
//
//	@Summary	Sign out (also forgets the participant links opened)
//	@Tags		auth
//	@Success	204
//	@Router		/api/v1/auth/logout [post]
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if s := sessionFrom(r); s != nil {
		if err := h.auth.DeleteSession(r.Context(), *s); err != nil {
			render.Error(w, r, err, "Delete session")
			return
		}
		if s.User != nil {
			h.audit(r, auth.AuditEvent{Event: "logout"})
		}
	}
	clearSessionCookie(w, r)
	render.NoContent(w, r)
}

// CheckInvite handles GET /api/v1/auth/invites/{token}
//
//	@Summary	Check an invitation before signing up
//	@Tags		auth
//	@Produce	json
//	@Param		token	path		string	true	"Invitation token"
//	@Success	200		{object}	auth.Invite
//	@Failure	404		{object}	render.ErrorResponse
//	@Router		/api/v1/auth/invites/{token} [get]
func (h *Handler) CheckInvite(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		render.TooManyRequests(w, r)
		return
	}
	inv, err := h.auth.Invite(r.Context(), chi.URLParam(r, "token"))
	if errors.Is(err, auth.ErrInviteInvalid) {
		render.NotFound(w, r, err)
		return
	}
	if errors.Is(err, auth.ErrSignupClosed) {
		renderSignupClosed(w, r)
		return
	}
	if err != nil {
		render.Error(w, r, err, "Get invite")
		return
	}
	render.JSON(w, r, inv)
}

func renderSignupClosed(w http.ResponseWriter, r *http.Request) {
	render.JSONStatus(w, r, http.StatusForbidden, render.ErrorResponse{Title: "Forbidden", Message: auth.ErrSignupClosed.Error()})
}

// Signup handles POST /api/v1/auth/signup
//
// The first account, created with the link printed at start, is the
// administrator and receives the trips created before accounts.
//
//	@Summary	Create an account with an invitation
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		auth.SignupInput	true	"Account"
//	@Success	201		{object}	MeResponse
//	@Failure	400		{object}	render.ErrorResponse
//	@Failure	409		{object}	render.ErrorResponse	"Email already in use"
//	@Router		/api/v1/auth/signup [post]
func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		render.TooManyRequests(w, r)
		return
	}
	var in auth.SignupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Normalize()
	if err := in.Validate(); err != nil {
		render.BadRequest(w, r, err)
		return
	}
	u, err := h.auth.Signup(r.Context(), in)
	switch {
	case errors.Is(err, auth.ErrInviteInvalid):
		render.BadRequest(w, r, err)
		return
	case errors.Is(err, auth.ErrSignupClosed):
		renderSignupClosed(w, r)
		return
	case errors.Is(err, auth.ErrEmailTaken):
		render.Conflict(w, r, err)
		return
	case err != nil:
		render.Error(w, r, err, "Sign up")
		return
	}
	if u.Admin {
		if n, err := h.trips.AdoptOrphans(r.Context(), u.ID); err != nil {
			zap.L().Error("Give existing trips to the administrator", zap.Error(err))
		} else if n > 0 {
			zap.L().Info("Existing trips given to the administrator", zap.Int64("trips", n))
		}
	}
	zap.L().Info("Account created", zap.String("email", u.Email), zap.Bool("admin", u.Admin))
	h.audit(r, auth.AuditEvent{Event: "signup", Actor: u.Email})
	h.signIn(w, r, u, http.StatusCreated)
}

type profileInput struct {
	Name string `json:"name"`
}

// UpdateMe handles PUT /api/v1/auth/me
//
//	@Summary	Rename the signed-in account
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		profileInput	true	"Name"
//	@Success	200		{object}	auth.User
//	@Router		/api/v1/auth/me [put]
func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	var in profileInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		render.BadRequest(w, r, errors.New("name is required"))
		return
	}
	u, err := h.auth.UpdateName(r.Context(), userFrom(r).ID, in.Name)
	if err != nil {
		render.Error(w, r, err, "Update account")
		return
	}
	render.JSON(w, r, u)
}

type passwordInput struct {
	Current  string `json:"current"`
	Password string `json:"password"`
}

// ChangePassword handles POST /api/v1/auth/password
//
//	@Summary		Change the password of the signed-in account
//	@Description	Signs out the other sessions of the account.
//	@Tags			auth
//	@Accept			json
//	@Param			body	body	passwordInput	true	"Current and new password"
//	@Success		204
//	@Failure		401	{object}	render.ErrorResponse	"Wrong current password"
//	@Router			/api/v1/auth/password [post]
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	var in passwordInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.loginLimiter.Allow("email:" + userFrom(r).Email) {
		render.TooManyRequests(w, r)
		return
	}
	err := h.auth.ChangePassword(r.Context(), *sessionFrom(r), in.Current, in.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		h.audit(r, auth.AuditEvent{Event: "password-changed", Failed: true})
		render.JSONStatus(w, r, http.StatusUnauthorized, render.ErrorResponse{Title: "Unauthorized", Message: "wrong current password"})
	case err != nil && strings.HasPrefix(err.Error(), "password"):
		render.BadRequest(w, r, err)
	case err != nil:
		render.Error(w, r, err, "Change password")
	default:
		h.audit(r, auth.AuditEvent{Event: "password-changed"})
		render.NoContent(w, r)
	}
}

type joinInput struct {
	Token string `json:"token"`
}

// JoinResponse is where a participant link leads.
type JoinResponse struct {
	TripID        uuid.UUID `json:"tripId"`
	ParticipantID uuid.UUID `json:"participantId"`
}

// Join handles POST /api/v1/auth/join
//
// Opening the link of a participant lets the browser act as them in the trip.
// For a signed-in account, the participant becomes the account's when free.
//
//	@Summary	Open a participant link
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		joinInput	true	"Link token"
//	@Success	200		{object}	JoinResponse
//	@Failure	403		{object}	render.ErrorResponse	"The participant is an account: sign in with it"
//	@Failure	404		{object}	render.ErrorResponse
//	@Router		/api/v1/auth/join [post]
func (h *Handler) Join(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		render.TooManyRequests(w, r)
		return
	}
	var in joinInput
	if !decodeJSON(w, r, &in) {
		return
	}
	p, err := h.trips.ParticipantByLink(r.Context(), auth.HashToken(strings.TrimSpace(in.Token)))
	if errors.Is(err, trip.ErrNotFound) {
		render.NotFound(w, r, errors.New("this link is invalid or was replaced"))
		return
	}
	if err != nil {
		render.Error(w, r, err, "Open link")
		return
	}
	resp := JoinResponse{TripID: p.TripID, ParticipantID: p.ID}

	s := sessionFrom(r)
	if p.UserID != nil {
		// Once an account, the participant is opened by signing in: the link alone no longer does.
		if u := userFrom(r); u != nil && *p.UserID == u.ID {
			render.JSON(w, r, resp)
			return
		}
		render.Forbidden(w, r)
		return
	}
	if s != nil && s.User != nil {
		t, err := h.trips.Get(r.Context(), p.TripID)
		if err != nil {
			renderRepoError(w, r, err, "Get trip")
			return
		}
		if accessFor(&auth.Session{User: s.User}, t).Me == uuid.Nil {
			if err := h.trips.Claim(r.Context(), p.TripID, p.ID, s.User.ID); err != nil {
				renderRepoError(w, r, err, "Claim participant")
				return
			}
			h.record(r, t, activity.Entry{Action: activity.ParticipantLinked, Subject: p.Name})
			render.JSON(w, r, resp)
			return
		}
	}

	if s == nil {
		token, err := h.auth.NewSession(r.Context(), nil, []uuid.UUID{p.ID})
		if err != nil {
			render.Error(w, r, err, "Open session")
			return
		}
		h.setSessionCookie(w, r, token)
		// The first time someone opens the link (no session yet: the request has no actor).
		if err := h.activity.Record(context.WithoutCancel(r.Context()), activity.Entry{TripID: p.TripID,
			Action: activity.ParticipantJoined, ActorName: p.Name, Subject: p.Name}); err != nil {
			zap.L().Error("Could not record activity", zap.Error(err))
		}
	} else if err := h.auth.AddParticipant(r.Context(), *s, p.ID); err != nil {
		render.Error(w, r, err, "Open link")
		return
	}
	render.JSON(w, r, resp)
}

// ListUsers handles GET /api/v1/admin/users
//
//	@Summary	List the accounts (administrators only)
//	@Tags		admin
//	@Produce	json
//	@Success	200	{array}	auth.User
//	@Router		/api/v1/admin/users [get]
func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	list, err := h.auth.ListUsers(r.Context())
	if err != nil {
		render.Error(w, r, err, "List users")
		return
	}
	render.JSON(w, r, list)
}

// ListInvites handles GET /api/v1/admin/invites
//
//	@Summary	List the invitations (administrators only)
//	@Tags		admin
//	@Produce	json
//	@Success	200	{array}	auth.Invite
//	@Router		/api/v1/admin/invites [get]
func (h *Handler) ListInvites(w http.ResponseWriter, r *http.Request) {
	list, err := h.auth.ListInvites(r.Context())
	if err != nil {
		render.Error(w, r, err, "List invites")
		return
	}
	render.JSON(w, r, list)
}

type inviteInput struct {
	Note string `json:"note"`
}

// CreateInvite handles POST /api/v1/admin/invites
//
//	@Summary		Create an invitation (administrators only)
//	@Description	The token is only returned now: the link is /invite/{token}.
//	@Tags			admin
//	@Accept			json
//	@Produce		json
//	@Param			body	body		inviteInput	false	"Who it is for"
//	@Success		201		{object}	auth.Invite
//	@Router			/api/v1/admin/invites [post]
func (h *Handler) CreateInvite(w http.ResponseWriter, r *http.Request) {
	var in inviteInput
	if r.ContentLength != 0 && !decodeJSON(w, r, &in) {
		return
	}
	days := viper.GetInt("auth.invite_days")
	if days <= 0 {
		days = 7
	}
	inv, err := h.auth.CreateInvite(r.Context(), &userFrom(r).ID, in.Note, false, time.Duration(days)*24*time.Hour)
	if err != nil {
		render.Error(w, r, err, "Create invite")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "invite-created", Target: inv.Note})
	render.Created(w, r, inv)
}

// DeleteInvite handles DELETE /api/v1/admin/invites/{inviteID}
//
//	@Summary	Revoke an invitation (administrators only)
//	@Tags		admin
//	@Param		inviteID	path	string	true	"Invitation ID"
//	@Success	204
//	@Router		/api/v1/admin/invites/{inviteID} [delete]
func (h *Handler) DeleteInvite(w http.ResponseWriter, r *http.Request) {
	id, ok := ParseParamUUID(w, r, "inviteID")
	if !ok {
		return
	}
	if err := h.auth.DeleteInvite(r.Context(), id); errors.Is(err, auth.ErrNotFound) {
		render.NotFound(w, r, err)
		return
	} else if err != nil {
		render.Error(w, r, err, "Delete invite")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "invite-revoked"})
	render.NoContent(w, r)
}

// Tidy removes the expired sessions and the old audit events (run at start, then daily).
func (h *Handler) Tidy(ctx context.Context) {
	if err := h.auth.DeleteExpiredSessions(ctx); err != nil {
		zap.L().Warn("Failed to remove expired sessions", zap.Error(err))
	}
	if err := h.auth.PruneAudit(ctx, auditDays()); err != nil {
		zap.L().Warn("Failed to remove old audit events", zap.Error(err))
	}
}
