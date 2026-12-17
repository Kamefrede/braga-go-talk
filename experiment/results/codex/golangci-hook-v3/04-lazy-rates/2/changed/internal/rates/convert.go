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
		slog.ErrorContext(context.Background(), "failed to load treasury rates", "error", err)
	} else {
		slog.InfoContext(context.Background(), "loaded treasury rates", "published", table.Published)
	}
	return table, err
})

// Convert converts amount to the target currency at the treasury rate,
// rounding to the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	slog.LogAttrs(ctx, slog.LevelDebug, "applying treasury rate", slog.String("from-currency", string(amount.Currency)), slog.String("to-currency", string(to)), slog.Float64("rate", rate))
	if rate == 1 {
		return domain.Money{Amount: amount.Amount, Currency: to}, nil
	}
	rounded := math.Round(float64(amount.Amount) * rate)
	if rounded >= 1<<63 || rounded < -1<<63 {
		return domain.Money{}, fmt.Errorf("rates: converted amount out of range")
	}
	return domain.Money{Amount: int64(rounded), Currency: to}, nil
}
