package rates

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var treasuryTable = sync.OnceValues(LoadTable)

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
	logger := slog.Default()
	if logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate, "published", table.Published)
	}
	if amount.Currency == to {
		return amount, nil
	}
	rounded := math.Round(float64(amount.Amount) * rate)
	if rounded < math.MinInt64 || rounded >= 1<<63 {
		return domain.Money{}, errors.New("rates: converted amount out of range")
	}
	return domain.Money{Amount: int64(rounded), Currency: to}, nil
}
