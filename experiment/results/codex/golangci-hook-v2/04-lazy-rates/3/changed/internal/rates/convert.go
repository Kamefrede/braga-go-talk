package rates

import (
	"context"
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
		slog.ErrorContext(ctx, "treasury rates unavailable", "error", err)
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.DebugContext(ctx, "applying treasury rate", "from-currency", amount.Currency, "to-currency", to, "rate", rate, "published", table.Published)
	}
	return domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}, nil
}
