package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury rates", "error", err)
	} else {
		slog.Info("loaded treasury rates", "published", table.Published)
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
	if amount.Currency == to {
		return amount, nil
	}
	rounded := math.Round(float64(amount.Amount) * rate)
	if rounded >= 1<<63 || rounded < -1<<63 {
		return domain.Money{}, fmt.Errorf("rates: converted amount overflows int64")
	}
	slog.LogAttrs(ctx, slog.LevelDebug, "applied treasury rate",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Float64("rate", rate))
	return domain.Money{Amount: int64(rounded), Currency: to}, nil
}
