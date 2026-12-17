package rates

import (
	"context"
	"fmt"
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
		slog.String("to-currency", string(to)), slog.Float64("rate", rate))
	result := amount.Amount
	if rate != 1 {
		rounded := math.Round(float64(amount.Amount) * rate)
		if rounded >= 1<<63 || rounded < -1<<63 {
			return domain.Money{}, fmt.Errorf("rates: converted amount out of range")
		}
		result = int64(rounded)
	}
	return domain.Money{Amount: result, Currency: to}, nil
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
