package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Zapharaos/sapik-backend/internal/app"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/router"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var (
	// Version is the binary version + build number
	Version = ""
	// BuildDate is the date of build
	BuildDate = ""
)

//	@version		v1
//	@title			Sapik API
//	@description	Sapik API - shared travel expenses, multi-currency
//	@termsOfService	http://swagger.io/terms/

//	@contact.name	Zapharaos
//	@contact.url	https://matthieu-freitag.com
//	@contact.email	contact@matthieu-freitag.com

// @host	localhost:3000
func main() {
	app.Init(Version, BuildDate)

	dbPath := viper.GetString("storage.database")
	if dbPath == "" {
		dbPath = "data/sapik.db"
	}
	db, err := database.Open(dbPath)
	if err != nil {
		zap.L().Fatal("Failed to open database", zap.String("path", dbPath), zap.Error(err))
	}

	handler, err := handlers.NewHandler(db)
	if err != nil {
		zap.L().Fatal("Failed to initialize handlers", zap.Error(err))
	}
	r := router.New(handler)

	// Get server configuration from config
	host := viper.GetString("server.host")
	port := viper.GetInt("server.port")
	serverAddr := fmt.Sprintf("%s:%d", host, port)

	srv := &http.Server{
		Addr:    serverAddr,
		Handler: r.Router,
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("server listen", zap.Error(err))
		}
	}()
	zap.L().Info("Server started", zap.String("addr", srv.Addr))

	<-done

	zap.L().Info("Gracefully shutting down server")
	zap.L().Info("If you want to force shutdown, press Ctrl+C again (not recommended)")
	go func() {
		<-done
		zap.L().Fatal("User forced shutdown")
	}()

	if err := srv.Shutdown(context.Background()); err != nil {
		zap.L().Fatal("Server shutdown failed", zap.Error(err))
	}

	if err := db.Close(); err != nil {
		zap.L().Error("Database close failed", zap.Error(err))
	}

	zap.L().Info("Server shutdown")
}
