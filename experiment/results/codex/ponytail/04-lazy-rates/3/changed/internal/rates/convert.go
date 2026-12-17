package rates

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rates failed", "error", err)
	} else {
		slog.Info("treasury rates loaded", "published", table.Published)
	}
	return table, err
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	slog.LogAttrs(ctx, slog.LevelDebug, "treasury rate selected",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)), slog.Float64("rate", rate))
	if amount.Currency == to {
		return amount, nil
	}
	converted := math.Round(float64(amount.Amount) * rate)
	if converted >= 1<<63 || converted < -1<<63 {
		return domain.Money{}, errors.New("rates: converted amount overflows int64")
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
