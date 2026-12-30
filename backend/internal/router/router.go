package router

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type Router struct {
	Router  *chi.Mux
	handler *handlers.Handler
}

func New(handler *handlers.Handler) *Router {
	r := chi.NewRouter()

	// A good base middleware stack
	r.Use(middleware.RequestID)
	// X-Forwarded-For is only honoured for the configured number of trusted proxies, otherwise
	// the connection address is used: a client cannot pretend another to get around the sign-in limit.
	if n := viper.GetInt("server.trusted_proxies"); n > 0 {
		r.Use(middleware.ClientIPFromXFFTrustedProxies(n))
	} else {
		r.Use(middleware.ClientIPFromRemoteAddr)
	}
	r.Use(middleware.Recoverer)

	r.Use(zapChiLogger(zap.L(), "router"))

	// Set a timeout value on the request context (ctx), that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(timeout)

	// Apply CORS middleware only if enabled in config
	if viper.GetBool("cors.enabled") {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   viper.GetStringSlice("cors.allowed_origins"),
			AllowedMethods:   viper.GetStringSlice("cors.allowed_methods"),
			AllowedHeaders:   viper.GetStringSlice("cors.allowed_headers"),
			ExposedHeaders:   []string{"Link", "Content-Disposition"},
			AllowCredentials: viper.GetBool("cors.allow_credentials"),
			MaxAge:           viper.GetInt("cors.max_age"),
		}))
		zap.L().Info("CORS enabled with origins", zap.Strings("allowed_origins", viper.GetStringSlice("cors.allowed_origins")))
	} else {
		zap.L().Info("CORS disabled")
	}

	router := &Router{
		Router:  r,
		handler: handler,
	}

	// Health check for uptime monitors, kept outside /api/v1.
	r.Get("/health", router.handler.Health)
	r.Head("/health", router.handler.Health)

	r.Route("/api/v1", func(r chi.Router) {
		h := router.handler
		r.Use(middleware.Compress(5))
		r.Use(handlers.SameOrigin)
		r.Use(h.LoadSession)
		r.Use(noStore)

		r.Route("/auth", func(r chi.Router) {
			r.Get("/me", h.Me)
			r.Get("/config", h.AuthConfig)
			r.Post("/login", h.Login)
			r.Post("/login/2fa", h.LoginSecondFactor)
			r.Get("/sso/login", h.SSOLogin)
			r.Get("/sso/callback", h.SSOCallback)
			r.Post("/logout", h.Logout)
			r.Get("/invites/{token}", h.CheckInvite)
			r.Post("/signup", h.Signup)
			r.Post("/join", h.Join)
			r.Get("/reset/{token}", h.CheckReset)
			r.Post("/reset", h.ResetPassword)
			r.With(handlers.RequireUser).Put("/me", h.UpdateMe)
			r.With(handlers.RequireUser).Post("/password", h.ChangePassword)
			r.With(handlers.RequireUser).Post("/sso/link", h.SSOLink)
			r.With(handlers.RequireUser).Delete("/sso/link", h.SSOUnlink)
			r.With(handlers.RequireUser).Post("/2fa/setup", h.BeginTwoFactor)
			r.With(handlers.RequireUser).Post("/2fa/enable", h.EnableTwoFactor)
			r.With(handlers.RequireUser).Post("/2fa/disable", h.DisableTwoFactor)
			r.With(handlers.RequireUser).Post("/2fa/recovery-codes", h.RenewRecoveryCodes)
		})

		r.Route("/admin", func(r chi.Router) {
			r.Use(handlers.RequireAdmin)
			r.Get("/users", h.ListUsers)
			r.Put("/users/{userID}", h.UpdateUser)
			r.Post("/users/{userID}/reset", h.CreateReset)
			r.Delete("/users/{userID}/2fa", h.ResetTwoFactor)
			r.Get("/invites", h.ListInvites)
			r.Post("/invites", h.CreateInvite)
			r.Delete("/invites/{inviteID}", h.DeleteInvite)
			r.Get("/settings", h.GetSettings)
			r.Put("/settings/signup", h.UpdateSignupSettings)
			r.Put("/settings/sso", h.UpdateSSOSettings)
			r.Get("/audit", h.ListAudit)
		})

		// Everything else needs an account or a participant link.
		r.Group(func(r chi.Router) {
			r.Use(handlers.RequireSession)

			r.Get("/rates", h.GetRate)

			r.Get("/brands", h.ListBrands)
			r.Get("/brands/{brandKey}/logo", h.GetBrandLogo)
			r.With(handlers.RequireUser).Post("/brands", h.CreateBrand)
			r.With(handlers.RequireUser).Delete("/brands/{brandKey}", h.DeleteBrand)

			r.Route("/trips", func(r chi.Router) {
				r.Get("/", h.ListTrips)
				r.With(handlers.RequireUser).Post("/", h.CreateTrip)
				r.With(handlers.RequireUser).Post("/import", h.ImportTrip)
				r.With(handlers.RequireUser).Post("/import/tricount", h.ImportTricount)

				r.Route("/{tripID}", func(r chi.Router) {
					r.Use(h.TripAccess)

					// Participants of the trip.
					r.Get("/", h.GetTrip)
					r.Get("/export", h.ExportTrip)
					r.Get("/balances", h.GetBalances)
					r.Get("/activity", h.ListActivity)
					r.Get("/budget", h.GetBudget)
					r.Put("/budget/mine", h.SetMyBudget)
					r.Delete("/participants/{participantID}/claim", h.Unclaim)

					r.Get("/expenses", h.ListExpenses)
					r.Post("/expenses", h.CreateExpense)
					r.Get("/expenses/{expenseID}", h.GetExpense)
					r.Put("/expenses/{expenseID}", h.UpdateExpense)
					r.Delete("/expenses/{expenseID}", h.DeleteExpense)
					r.Post("/expenses/{expenseID}/images", h.UploadImages)

					// Its owner only.
					r.Group(func(r chi.Router) {
						r.Use(handlers.RequireOwner)
						r.Put("/", h.UpdateTrip)
						r.Delete("/", h.DeleteTrip)
						r.Post("/archive", h.ArchiveTrip)
						r.Post("/duplicate", h.DuplicateTrip)
						r.Get("/backup", h.BackupTrip)
						r.Put("/budget/group", h.SetGroupBudget)

						r.Post("/participants", h.AddParticipant)
						r.Put("/participants/{participantID}", h.UpdateParticipant)
						r.Delete("/participants/{participantID}", h.DeleteParticipant)
						r.Post("/participants/{participantID}/link", h.CreateLink)
						r.Delete("/participants/{participantID}/link", h.DeleteLink)
						r.Post("/participants/{participantID}/claim", h.Claim)

						r.Post("/categories", h.AddCategory)
						r.Put("/categories/{categoryID}", h.UpdateCategory)
						r.Delete("/categories/{categoryID}", h.DeleteCategory)

						r.Post("/tags", h.AddTag)
						r.Put("/tags/{tagID}", h.UpdateTag)
						r.Delete("/tags/{tagID}", h.DeleteTag)
						r.Post("/labels/import", h.ImportLabels)
					})
				})
			})

			r.Get("/images/{imageID}", h.GetImage)
			r.Put("/images/{imageID}", h.UpdateImage)
			r.Delete("/images/{imageID}", h.DeleteImage)
		})
	})

	return router
}

// noStore keeps API answers out of shared caches (they depend on the session).
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Cookie")
		next.ServeHTTP(w, r)
	})
}

// timeout ends the requests after a minute, except the uploads and imports:
// they last as long as the connection of the sender needs.
func timeout(next http.Handler) http.Handler {
	limited := middleware.Timeout(60 * time.Second)(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (strings.HasSuffix(r.URL.Path, "/images") || strings.HasPrefix(r.URL.Path, "/api/v1/trips/import")) {
			next.ServeHTTP(w, r)
			return
		}
		limited.ServeHTTP(w, r)
	})
}

// PrintAllRoutes prints all routes to the console
func (router *Router) PrintAllRoutes() {
	walkFunc := func(method string, route string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		fmt.Printf("%s %s\n", method, route)
		return nil
	}

	if err := chi.Walk(router.Router, walkFunc); err != nil {
		fmt.Printf("Logging err: %s\n", err.Error())
	}
}
