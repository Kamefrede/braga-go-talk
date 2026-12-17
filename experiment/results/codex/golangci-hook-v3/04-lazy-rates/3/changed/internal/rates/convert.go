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
		slog.ErrorContext(context.Background(), "loading treasury rates failed", "error", err)
	} else {
		slog.InfoContext(context.Background(), "treasury rates loaded", "published", table.Published)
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
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate)
	}
	if rate == 1 {
		return domain.Money{Amount: amount.Amount, Currency: to}, nil
	}
	converted := math.Round(float64(amount.Amount) * rate)
	if converted >= 1<<63 || converted < -1<<63 {
		return domain.Money{}, errors.New("rates: converted amount out of range")
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
