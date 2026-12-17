package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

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
		slog.String("to-currency", string(to)),
		slog.Float64("rate", rate))
	if amount.Currency == to {
		return amount, nil
	}
	return domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}, nil
}

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "loading treasury rates failed", "error", err)
	} else {
		slog.InfoContext(context.Background(), "treasury rates loaded", "published", table.Published)
	}
	return table, err
})
