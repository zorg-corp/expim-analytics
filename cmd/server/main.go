package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/api"
	"expim-analytics/internal/storage/sqlite"
	"expim-analytics/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dbPath := flag.String("db", "data/analytics.db", "SQLite database file path")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := sqlite.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	defer func() {
		if err := database.Close(); err != nil {
			slog.Error("close database", "error", err)
		}
	}()

	if err := database.Migrate(ctx); err != nil {
		return err
	}

	store := sqlite.NewStore(database)
	if err := store.Seed(ctx, analytics.DefaultSeed()); err != nil {
		return err
	}

	static, err := web.Handler()
	if err != nil {
		return err
	}

	service := analytics.NewService(store)
	server := &http.Server{
		Addr: *addr,
		Handler: api.New(api.Dependencies{
			Health:   analytics.NewHealth(database),
			Static:   static,
			Reports:  service,
			Commands: analytics.NewLedger(store),
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()

	slog.Info("http server listening", "addr", *addr, "db", *dbPath)

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
