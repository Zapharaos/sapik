package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

const (
	ssoCookie = "sapik_sso"
	ssoPath   = "/api/v1/auth/sso"
)

// ssoFlow is a sign-in under way at the provider.
type ssoFlow struct {
	nonce, verifier string
	// next is the page to open once signed in.
	next string
	// link is the account to link the identity to (uuid.Nil to sign in).
	link uuid.UUID
}

func ssoRedirectURL() string {
	return strings.TrimRight(viper.GetString("auth.public_url"), "/") + ssoPath + "/callback"
}

// startSSO remembers a sign-in and returns the page of the provider. The
// cookie ties it to this browser: the answer sent to someone else is refused.
func (h *Handler) startSSO(w http.ResponseWriter, r *http.Request, flow ssoFlow) (string, error) {
	p, err := h.auth.Provider(r.Context(), ssoRedirectURL())
	if err != nil {
		return "", err
	}
	flow.nonce, flow.verifier = auth.NewToken(), oauth2.GenerateVerifier()
	state := h.ssoFlows.Put(flow)
	http.SetCookie(w, &http.Cookie{Name: ssoCookie, Value: state, Path: ssoPath, MaxAge: 600,
		HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode})
	return p.AuthURL(state, flow.nonce, flow.verifier), nil
}

// safeNext only keeps a page of the app, never another website.
func safeNext(next string) string {
	u, err := url.Parse(next)
	if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.Contains(next, `\`) {
		return "/"
	}
	return next
}

// SSOLogin handles GET /api/v1/auth/sso/login
//
//	@Summary	Sign in with the identity provider (opened by the browser)
//	@Tags		auth
//	@Param		next	query	string	false	"Page to open once signed in"
//	@Success	302
//	@Router		/api/v1/auth/sso/login [get]
func (h *Handler) SSOLogin(w http.ResponseWriter, r *http.Request) {
	if !h.tokenLimiter.Allow(clientIP(r)) {
		http.Redirect(w, r, "/login?ssoError=too-many", http.StatusFound)
		return
	}
	to, err := h.startSSO(w, r, ssoFlow{next: safeNext(r.URL.Query().Get("next"))})
	if err != nil {
		zap.L().Warn("SSO: cannot start", zap.Error(err))
		to = "/login?ssoError=failed"
	}
	http.Redirect(w, r, to, http.StatusFound)
}

// SSOLinkResponse is the page of the provider to go to.
type SSOLinkResponse struct {
	URL string `json:"url"`
}

type ssoLinkInput struct {
	Password string `json:"password"`
	// Code is needed when two-factor authentication is on: the identity will sign in without it.
	Code string `json:"code"`
}

// SSOLink handles POST /api/v1/auth/sso/link
//
//	@Summary	Start linking the signed-in account to an identity of the provider
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		ssoLinkInput	true	"Current password, and code of the app (or recovery code) with two-factor authentication"
//	@Success	200		{object}	SSOLinkResponse
//	@Failure	400		{object}	render.ErrorResponse	"Wrong code"
//	@Failure	401		{object}	render.ErrorResponse	"Wrong password"
//	@Failure	502		{object}	render.ErrorResponse	"The provider does not answer"
//	@Router		/api/v1/auth/sso/link [post]
func (h *Handler) SSOLink(w http.ResponseWriter, r *http.Request) {
	var in ssoLinkInput
	if !decodeJSON(w, r, &in) || !h.checkOwnPassword(w, r, in.Password) {
		return
	}
	if u := userFrom(r); u.TwoFactor && !h.checkCode(w, r, *u, in.Code) {
		return
	}
	to, err := h.startSSO(w, r, ssoFlow{link: userFrom(r).ID})
	if err != nil {
		render.BadGateway(w, r, err)
		return
	}
	render.JSON(w, r, SSOLinkResponse{URL: to})
}

// SSOUnlink handles DELETE /api/v1/auth/sso/link
//
//	@Summary	Unlink the signed-in account from the identity provider
//	@Tags		auth
//	@Success	204
//	@Failure	409	{object}	render.ErrorResponse	"The account has no password"
//	@Router		/api/v1/auth/sso/link [delete]
func (h *Handler) SSOUnlink(w http.ResponseWriter, r *http.Request) {
	err := h.auth.UnlinkIdentity(r.Context(), *userFrom(r))
	if errors.Is(err, auth.ErrNoPassword) {
		render.Conflict(w, r, err)
		return
	}
	if err != nil {
		render.Error(w, r, err, "Unlink identity")
		return
	}
	h.audit(r, auth.AuditEvent{Event: "sso-unlinked"})
	render.NoContent(w, r)
}

// ssoErrors are the codes the app explains, by error.
var ssoErrors = map[error]string{
	auth.ErrEmailTaken:    "exists",
	auth.ErrSignupClosed:  "closed",
	auth.ErrIdentityEmail: "email",
	auth.ErrIdentityTaken: "taken",
	errSSODenied:          "denied",
	errDisabled:           "disabled",
}

var (
	errSSODenied = errors.New("not in an allowed group")
	errDisabled  = errors.New("this account is disabled")
)

// SSOCallback handles GET /api/v1/auth/sso/callback
//
// The browser is on a redirect here: errors go back to the app as ?ssoError=.
//
//	@Summary	Where the identity provider sends the browser back
//	@Tags		auth
//	@Param		code	query	string	false	"Authorization code"
//	@Param		state	query	string	false	"State of the sign-in"
//	@Success	302
//	@Router		/api/v1/auth/sso/callback [get]
func (h *Handler) SSOCallback(w http.ResponseWriter, r *http.Request) {
	page := "/login"
	// Recorded if refused, once a sign-in started here is recognized: anyone can call this address.
	var failed auth.AuditEvent
	to, err := func() (string, error) {
		q := r.URL.Query()
		cookie, err := r.Cookie(ssoCookie)
		if err != nil || cookie.Value != q.Get("state") {
			return "", errors.New("not the browser that started the sign-in")
		}
		http.SetCookie(w, &http.Cookie{Name: ssoCookie, Path: ssoPath, MaxAge: -1, HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode})
		flow, ok := h.ssoFlows.Take(cookie.Value)
		if !ok {
			return "", errors.New("unknown or expired sign-in")
		}
		failed = auth.AuditEvent{Event: "sso-login", Failed: true}
		if flow.link != uuid.Nil {
			page = "/account"
			failed.Event = "sso-linked"
		}
		p, err := h.auth.Provider(r.Context(), ssoRedirectURL())
		if err != nil {
			return "", err
		}
		id, err := p.Exchange(r.Context(), q.Get("code"), flow.verifier, flow.nonce)
		if err != nil {
			return "", err
		}
		if flow.link != uuid.Nil {
			failed.Target = id.Email
		} else {
			failed.Actor = id.Email
		}
		if !p.Allows(id) {
			return "", errSSODenied
		}
		if flow.link != uuid.Nil {
			return page, h.finishSSOLink(r, flow.link, id)
		}
		u, err := h.finishSSOLogin(w, r, p, id)
		if u.Email != "" {
			failed.Actor = u.Email
		}
		return flow.next, err
	}()
	if err != nil {
		zap.L().Warn("SSO refused", zap.Error(err))
		if failed.Event != "" {
			h.audit(r, failed)
		}
		code := "failed"
		for known, c := range ssoErrors {
			if errors.Is(err, known) {
				code = c
			}
		}
		to = page + "?ssoError=" + code
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func (h *Handler) finishSSOLink(r *http.Request, userID uuid.UUID, id auth.Identity) error {
	if u := userFrom(r); u == nil || u.ID != userID {
		return errors.New("signed out, or in to another account, meanwhile")
	}
	if err := h.auth.LinkIdentity(r.Context(), userID, id); err != nil {
		return err
	}
	h.audit(r, auth.AuditEvent{Event: "sso-linked", Target: id.Email})
	return nil
}

// finishSSOLogin opens a session for the account of an identity, returned even when refused.
func (h *Handler) finishSSOLogin(w http.ResponseWriter, r *http.Request, p *auth.Provider, id auth.Identity) (auth.User, error) {
	ctx := r.Context()
	u, err := h.auth.UserByIdentity(ctx, id)
	if errors.Is(err, auth.ErrNotFound) {
		if u, err = h.auth.SignupSSO(ctx, id); err == nil {
			h.audit(r, auth.AuditEvent{Event: "sso-signup", Actor: u.Email})
		}
	}
	if err != nil {
		return u, err
	}
	if u.Disabled {
		return u, errDisabled
	}
	if admin, managed := p.Admin(id); managed && admin != u.Admin {
		changed, err := h.auth.SetAccess(ctx, u.ID, &admin, nil)
		switch {
		case errors.Is(err, auth.ErrLastAdmin):
			zap.L().Warn("SSO: the last administrator is kept", zap.String("user", u.Email))
		case err != nil:
			return u, err
		default:
			u = changed
			h.audit(r, auth.AuditEvent{Event: adminEvent(admin), Actor: "SSO", Target: u.Email})
		}
	}
	// The second factor is left to the provider.
	if _, err := h.openSession(w, r, u); err != nil {
		return u, err
	}
	h.audit(r, auth.AuditEvent{Event: "sso-login", Actor: u.Email})
	return u, nil
}
