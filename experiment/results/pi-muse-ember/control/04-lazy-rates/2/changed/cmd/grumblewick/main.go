// Command grumblewick runs the Grumblewick Savings & Loan API.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"grumblewick/internal/api"
	"grumblewick/internal/ledger"
	"grumblewick/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	// Packages without an injected logger (e.g. rates, logging its one-time
	// treasury load) should use the same handler as the rest of the app.
	slog.SetDefault(logger)
	if err := run(ctx, logger); err != nil {
		logger.ErrorContext(ctx, "grumblewick stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	addr := cmp.Or(os.Getenv("GRUMBLEWICK_ADDR"), ":8080")
	st := store.Seeded()
	lc := ledger.NewClient(st, 40*time.Millisecond, logger)
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(st, lc, logger),
		ReadHeaderTimeout: 5 * time.Second,
	}

	shutdownDone := make(chan struct{})
	stopShutdown := context.AfterFunc(ctx, func() {
		defer close(shutdownDone)
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.ErrorContext(shutdownCtx, "graceful shutdown failed", "error", err)
		}
	})
	defer stopShutdown()

	logger.InfoContext(ctx, "grumblewick is open for business", "listen-addr", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownDone
	logger.InfoContext(ctx, "grumblewick has closed its doors")
	return nil
}
