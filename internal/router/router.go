package router

import (
	"fmt"
	"net/http"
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
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	r.Use(zapChiLogger(zap.L(), "router"))

	// Set a timeout value on the request context (ctx), that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(middleware.Timeout(60 * time.Second))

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
		r.Get("/rates", router.handler.GetRate)

		r.Get("/brands", router.handler.ListBrands)
		r.Post("/brands", router.handler.CreateBrand)
		r.Get("/brands/{brandKey}/logo", router.handler.GetBrandLogo)
		r.Delete("/brands/{brandKey}", router.handler.DeleteBrand)

		r.Route("/trips", func(r chi.Router) {
			r.Get("/", router.handler.ListTrips)
			r.Post("/", router.handler.CreateTrip)

			r.Route("/{tripID}", func(r chi.Router) {
				r.Get("/", router.handler.GetTrip)
				r.Put("/", router.handler.UpdateTrip)
				r.Delete("/", router.handler.DeleteTrip)
				r.Post("/archive", router.handler.ArchiveTrip)
				r.Post("/duplicate", router.handler.DuplicateTrip)
				r.Get("/export", router.handler.ExportTrip)
				r.Get("/balances", router.handler.GetBalances)

				r.Post("/participants", router.handler.AddParticipant)
				r.Put("/participants/{participantID}", router.handler.UpdateParticipant)
				r.Delete("/participants/{participantID}", router.handler.DeleteParticipant)

				r.Post("/categories", router.handler.AddCategory)
				r.Put("/categories/{categoryID}", router.handler.UpdateCategory)
				r.Delete("/categories/{categoryID}", router.handler.DeleteCategory)

				r.Get("/expenses", router.handler.ListExpenses)
				r.Post("/expenses", router.handler.CreateExpense)
				r.Get("/expenses/{expenseID}", router.handler.GetExpense)
				r.Put("/expenses/{expenseID}", router.handler.UpdateExpense)
				r.Delete("/expenses/{expenseID}", router.handler.DeleteExpense)
				r.Post("/expenses/{expenseID}/images", router.handler.UploadImages)
			})
		})

		r.Get("/images/{imageID}", router.handler.GetImage)
		r.Put("/images/{imageID}", router.handler.UpdateImage)
		r.Delete("/images/{imageID}", router.handler.DeleteImage)
	})

	return router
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
