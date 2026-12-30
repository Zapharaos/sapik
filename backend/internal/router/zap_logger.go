package router

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// Source: https://github.com/leosunmo/zapchi

// zapChiLogger is a Chi middleware that logs each request received.
func zapChiLogger(logger *zap.Logger, name string) func(next http.Handler) http.Handler {
	logger = zap.New(logger.Core(), zap.AddCallerSkip(1)).Named(name)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			t1 := time.Now()
			defer func() {
				logger.Info("served",
					zap.String("method", r.Method),
					zap.String("path", loggedPath(r)),
					zap.Int("status", ww.Status()),
					zap.String("reqId", middleware.GetReqID(r.Context())),
					zap.String("clientIp", middleware.GetClientIP(r.Context())),
					zap.String("proto", r.Proto),
					zap.Duration("latency", time.Since(t1)),
					zap.Int("size", ww.BytesWritten()))
			}()
			next.ServeHTTP(ww, r)
		})
	}
}

// loggedPath is the path of a request, without the secret of an invitation or
// password link ("/api/v1/auth/reset/{token}").
func loggedPath(r *http.Request) string {
	if chi.URLParam(r, "token") != "" {
		return chi.RouteContext(r.Context()).RoutePattern()
	}
	return r.URL.Path
}
