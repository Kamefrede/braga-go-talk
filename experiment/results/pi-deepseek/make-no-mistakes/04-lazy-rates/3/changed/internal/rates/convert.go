package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var (
	tableOnce      sync.Once
	cachedTable    Table
	cachedTableErr error
)

// rateTable returns the treasury rate table, loading it the first time it is
// needed. Every caller receives the same table, or the same error if loading
// failed.
func rateTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "rates: loading treasury rate table")
		cachedTable, cachedTableErr = LoadTable()
		if cachedTableErr != nil {
			slog.ErrorContext(ctx, "rates: loading treasury rate table failed",
				"error", cachedTableErr,
				"duration", time.Since(start),
			)
			return
		}
		slog.InfoContext(ctx, "rates: treasury rate table loaded",
			"published", cachedTable.Published,
			"currency-count", len(cachedTable.perEUR),
			"duration", time.Since(start),
		)
	})
	return cachedTable, cachedTableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := rateTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.WarnContext(ctx, "rates: conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "rates: amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
	)
	return converted, nil
}
