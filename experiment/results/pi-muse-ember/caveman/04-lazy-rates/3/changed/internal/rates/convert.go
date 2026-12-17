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

// loadTable loads the treasury rate table on first use, exactly once for
// the life of the process. Every caller shares the same table, or the same
// error if loading failed.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Info("rates: loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("rates: loading treasury rate table failed",
			"error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("rates: treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "rates: conversion unavailable",
			"from-currency", amount.Currency, "to-currency", to,
			"amount", amount.Amount, "error", err)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "rates: conversion failed",
			"from-currency", amount.Currency, "to-currency", to,
			"amount", amount.Amount, "error", err)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "rates: amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"from-amount", amount.Amount, "to-amount", converted.Amount,
		"rate", rate)
	return converted, nil
}
