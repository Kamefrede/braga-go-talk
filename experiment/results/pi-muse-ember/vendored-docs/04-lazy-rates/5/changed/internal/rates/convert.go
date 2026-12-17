package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTableOnce lazily loads the treasury table on first use, exactly once
// for the life of the process. sync.OnceValues caches both the table and
// any error, so every caller observes the same result and LoadTable is
// never called again (notably, not at startup and not on every request).
var loadTableOnce = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "rates: loading treasury table failed",
			slog.Any("error", err),
			slog.Duration("load-duration", time.Since(start)),
		)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "rates: loaded treasury table",
		slog.Time("published", table.Published),
		slog.Duration("load-duration", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTableOnce()
	if err != nil {
		slog.ErrorContext(ctx, "rates: conversion failed, treasury table unavailable",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Any("error", err),
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "rates: conversion failed",
			slog.String("from-currency", string(amount.Currency)),
			slog.String("to-currency", string(to)),
			slog.Any("error", err),
		)
		return domain.Money{}, fmt.Errorf("rates: convert %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "rates: converted amount",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("amount", amount.Amount),
		slog.Int64("converted-amount", converted.Amount),
		slog.Float64("rate", rate),
	)
	return converted, nil
}
