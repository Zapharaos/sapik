package handlers

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/handlers/render"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// SessionCookie is the name of the cookie holding the session token.
const SessionCookie = "sapik_session"

type contextKey int

const (
	sessionKey contextKey = iota
	tripKey
	accessKey
)

// Access is what a request may do in a trip.
type Access struct {
	// Owner manages the trip: settings, participants, links.
	Owner bool
	// Me is the participant the request acts as (uuid.Nil when none). Their
	// personal expenses are the only ones shown.
	Me uuid.UUID
}

// Allowed tells whether the trip can be seen at all.
func (a Access) Allowed() bool {
	return a.Owner || a.Me != uuid.Nil
}

// Role is "owner" or "member".
func (a Access) Role() string {
	if a.Owner {
		return "owner"
	}
	return "member"
}

// accessFor works out what a session may do in a trip.
func accessFor(s *auth.Session, t trip.Trip) Access {
	var a Access
	if s == nil {
		return a
	}
	if s.User != nil {
		a.Owner = t.OwnerID != nil && *t.OwnerID == s.User.ID
		for _, p := range t.Participants {
			if p.UserID != nil && *p.UserID == s.User.ID {
				a.Me = p.ID
			}
		}
	}
	if a.Me == uuid.Nil {
		for _, p := range t.Participants {
			for _, id := range s.Participants {
				if p.ID == id {
					a.Me = p.ID
				}
			}
		}
	}
	return a
}

// sessionFrom returns the session of a request (nil when signed out).
func sessionFrom(r *http.Request) *auth.Session {
	s, _ := r.Context().Value(sessionKey).(*auth.Session)
	return s
}

// userFrom returns the signed-in account of a request (nil for none).
func userFrom(r *http.Request) *auth.User {
	if s := sessionFrom(r); s != nil {
		return s.User
	}
	return nil
}

// tripFrom returns the trip loaded by TripAccess.
func tripFrom(r *http.Request) trip.Trip {
	t, _ := r.Context().Value(tripKey).(trip.Trip)
	return t
}

// accessFrom returns the access computed by TripAccess.
func accessFrom(r *http.Request) Access {
	a, _ := r.Context().Value(accessKey).(Access)
	return a
}

// decorate tells, in a trip sent back, what the request may do in it.
func decorate(r *http.Request, t *trip.Trip) {
	a := accessFor(sessionFrom(r), *t)
	t.Role = a.Role()
	t.Me = nil
	if a.Me != uuid.Nil {
		me := a.Me
		t.Me = &me
	}
}

// secureRequest tells whether the request came over HTTPS (directly or through the proxy).
func secureRequest(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" || viper.GetBool("auth.secure_cookie")
}

// setSessionCookie sends the session cookie.
func (h *Handler) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(h.auth.SessionTTL / time.Second),
		HttpOnly: true,
		Secure:   secureRequest(r),
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSessionCookie removes the session cookie.
func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: SessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: secureRequest(r), SameSite: http.SameSiteLaxMode})
}

// LoadSession reads the session cookie of every request.
func (h *Handler) LoadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" {
			next.ServeHTTP(w, r)
			return
		}
		s, err := h.auth.Session(r.Context(), cookie.Value)
		if errors.Is(err, auth.ErrNotFound) {
			clearSessionCookie(w, r)
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			render.Error(w, r, err, "Load session")
			return
		}
		if s.Renewed {
			h.setSessionCookie(w, r, cookie.Value)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), sessionKey, &s)))
	})
}

// RequireSession lets through signed-in accounts and sessions opened by a participant link.
func RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s := sessionFrom(r)
		if s == nil || (s.User == nil && len(s.Participants) == 0) {
			render.Unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireUser lets through signed-in accounts only.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if userFrom(r) == nil {
			render.Unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin lets through administrators only.
func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := userFrom(r)
		if u == nil {
			render.Unauthorized(w, r)
			return
		}
		if !u.Admin {
			render.Forbidden(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// TripAccess loads the trip of the URL and checks that the request may see
// it. A trip out of reach answers 404, as if it did not exist.
func (h *Handler) TripAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := ParseParamUUID(w, r, "tripID")
		if !ok {
			return
		}
		t, err := h.trips.Get(r.Context(), id)
		if err != nil {
			renderRepoError(w, r, err, "Get trip")
			return
		}
		a := accessFor(sessionFrom(r), t)
		if !a.Allowed() {
			render.NotFound(w, r, trip.ErrNotFound)
			return
		}
		ctx := context.WithValue(r.Context(), tripKey, t)
		ctx = context.WithValue(ctx, accessKey, a)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequireOwner lets through the owner of the trip loaded by TripAccess.
func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !accessFrom(r).Owner {
			render.Forbidden(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SameOrigin refuses changes sent from another website (cross-site request
// forgery), on top of the SameSite cookie.
func SameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			render.Forbidden(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host {
				zap.L().Debug("Cross-origin request refused", zap.String("origin", origin), zap.String("host", r.Host))
				render.Forbidden(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// clientIP is the address requests are rate limited by.
func clientIP(r *http.Request) string {
	if ip := middleware.GetClientIP(r.Context()); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
