package rates

import (
	"context"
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
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate)
	}
	if amount.Currency == to {
		return amount, nil
	}
	return domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}, nil
}
