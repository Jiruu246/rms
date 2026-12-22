package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/Jiruu246/rms/internal/config"
	_ "github.com/Jiruu246/rms/internal/docs"
	"github.com/Jiruu246/rms/internal/middlewares"
	"github.com/Jiruu246/rms/internal/r2storage"
	"github.com/Jiruu246/rms/internal/server"
	"github.com/Jiruu246/rms/pkg/database"
	"github.com/joho/godotenv"
)

// @title						RMS API
// @version						1.0
// @description					Restaurant Management System HTTP API.
// @contact.name				RMS
// @BasePath					/api
// @securityDefinitions.apikey	BearerAuth
// @in							header
// @name						Authorization
// @description					Type "Bearer" followed by a space and the JWT access token.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run owns every resource the server needs, so its deferred cleanups (e.g.
// closing the database) still execute on failure; only main calls os.Exit.
func run() error {
	ctx := context.Background()

	err := godotenv.Load(".env")
	if err != nil {
		fmt.Println("No .env file found, relying on environment variables")
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config:\n%w", err)
	}

	db, err := database.NewEntClient(cfg.Database.URL)
	if err != nil {
		return fmt.Errorf("failed to init database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "failed to close database: %v\n", err)
		}
	}()

	storageProvider, err := r2storage.NewProvider(cfg.R2)
	if err != nil {
		return fmt.Errorf("failed to init storage provider: %w", err)
	}

	srv := server.New(cfg, db, storageProvider, server.Middlewares{
		RestrictiveCORS: middlewares.RestrictiveCORS,
		JWTMiddleware:   middlewares.JWTMiddleware,
	})

	// Register for signals before starting, so an early SIGTERM is not missed.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	// Buffered so the goroutine can exit even if nobody is receiving.
	serverErr := make(chan error, 1)
	go func() {
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("server start failed: %w", err)
	case <-quit:
	}
	fmt.Println("shutdown initiated")

	ctxShut, cancel := context.WithTimeout(ctx, cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(ctxShut); err != nil {
		return fmt.Errorf("server forced to shutdown: %w", err)
	}

	fmt.Println("server exited")
	return nil
}
