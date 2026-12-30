package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/app"
	"github.com/Zapharaos/sapik-backend/internal/backup"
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
	// sapik-backend reset-password <email>: prints a link to choose a new
	// password, for an administrator who forgot theirs.
	if len(os.Args) == 3 && os.Args[1] == "reset-password" {
		link, err := handler.PasswordLink(context.Background(), os.Args[2])
		if err != nil {
			fmt.Fprintln(os.Stderr, "No password link for", os.Args[2]+":", err)
			os.Exit(1)
		}
		fmt.Println(link)
		return
	}

	// sapik-backend disable-2fa <email>: for an administrator who lost their
	// authenticator app and their recovery codes.
	if len(os.Args) == 3 && os.Args[1] == "disable-2fa" {
		if err := handler.DisableTwoFactorOf(context.Background(), os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "Two-factor authentication not disabled for", os.Args[2]+":", err)
			os.Exit(1)
		}
		fmt.Println("Two-factor authentication disabled for", os.Args[2])
		return
	}

	if err := handler.Bootstrap(context.Background()); err != nil {
		zap.L().Fatal("Failed to prepare the first account", zap.Error(err))
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	// Apart from the backups, which can be disabled.
	go func() {
		for {
			handler.Tidy(ctx)
			select {
			case <-ctx.Done():
				return
			case <-time.After(24 * time.Hour):
			}
		}
	}()
	if viper.GetBool("backup.enabled") {
		cfg := backup.Config{
			Dir:        viper.GetString("backup.dir"),
			UploadsDir: viper.GetString("storage.uploads"),
			At:         viper.GetString("backup.at"),
			Keep:       viper.GetInt("backup.keep"),
		}
		if err := backup.Schedule(ctx, db, cfg); err != nil {
			zap.L().Fatal("Failed to schedule backups", zap.Error(err))
		}
		zap.L().Info("Nightly backups scheduled", zap.String("at", cfg.At), zap.String("dir", cfg.Dir))
	}

	r := router.New(handler)

	// Get server configuration from config
	host := viper.GetString("server.host")
	port := viper.GetInt("server.port")
	serverAddr := fmt.Sprintf("%s:%d", host, port)

	srv := &http.Server{
		Addr:              serverAddr,
		Handler:           r.Router,
		ReadHeaderTimeout: 10 * time.Second,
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

	stop()
	if err := srv.Shutdown(context.Background()); err != nil {
		zap.L().Fatal("Server shutdown failed", zap.Error(err))
	}

	if err := db.Close(); err != nil {
		zap.L().Error("Database close failed", zap.Error(err))
	}

	zap.L().Info("Server shutdown")
}
