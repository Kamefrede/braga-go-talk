package rates

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table on first use and caches the
// result for the life of the process. sync.OnceValues guarantees the
// loader runs at most once: concurrent callers block until it finishes,
// and every caller thereafter receives the same table — or the same
// error, if loading failed. Nothing is loaded at startup.
var loadTable = sync.OnceValues(func() (Table, error) {
	// The loader has no caller's context: OnceValues runs it on behalf of
	// whichever caller arrives first, and its result is shared by all.
	ctx := context.Background()
	slog.Default().InfoContext(ctx, "rates: loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "rates: failed to load treasury rate table", "error", err)
		return Table{}, err
	}
	slog.Default().InfoContext(ctx, "rates: loaded treasury rate table", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "rates: treasury rate table unavailable", "error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "rates: conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	slog.Default().DebugContext(ctx, "rates: treasury rate selected",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
		"published", table.Published,
	)

	// Returning the amount unchanged avoids float64 precision loss (and
	// possible overflow) when from and to are the same currency. The rate
	// lookup above has already validated the currency.
	if amount.Currency == to {
		return amount, nil
	}

	rounded := math.Round(float64(amount.Amount) * rate)
	if rounded < math.MinInt64 || rounded >= 1<<63 {
		err := errors.New("rates: converted amount out of range")
		slog.Default().ErrorContext(ctx, "rates: conversion out of range",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	return domain.Money{
		Amount:   int64(rounded),
		Currency: to,
	}, nil
}
