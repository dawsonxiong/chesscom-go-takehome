// Command server runs the Go game HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"

	"gogame/internal/api"
	"gogame/internal/store"
	"gogame/migrations"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, dsnFromEnv(), 90*time.Second)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := store.Migrate(ctx, db, migrations.FS); err != nil {
		return err
	}
	log.Info("database ready")

	st := store.New(db)
	hub := api.NewHub()
	shutdown := make(chan struct{})
	h := api.NewHandler(api.NewService(st, hub, log), hub, st, log, shutdown)

	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           h.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: SSE responses are intentionally long-lived. Normal
		// handlers are bounded by their database calls instead.
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}
	srv.RegisterOnShutdown(func() { close(shutdown) })

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// dsnFromEnv builds the MySQL DSN from discrete variables (as provided by a
// Kubernetes Secret) using the driver's own formatter, so passwords with
// special characters are escaped correctly.
func dsnFromEnv() string {
	cfg := mysql.NewConfig()
	cfg.User = env("DB_USER", "gogame")
	cfg.Passwd = env("DB_PASSWORD", "gogame")
	cfg.Net = "tcp"
	cfg.Addr = env("DB_HOST", "127.0.0.1") + ":" + env("DB_PORT", "3306")
	cfg.DBName = env("DB_NAME", "gogame")
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	return cfg.FormatDSN()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
