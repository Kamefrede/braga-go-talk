package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable fetches the treasury table at most once, caching both the result
// and any error so every caller sees the same table or the same failure.
var loadTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "treasury table load failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury table loaded",
		"published-date", table.Published.Format(time.DateOnly))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.WarnContext(ctx, "conversion rate unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
		"amount", amount.Amount,
		"converted-amount", converted.Amount)
	return converted, nil
}
