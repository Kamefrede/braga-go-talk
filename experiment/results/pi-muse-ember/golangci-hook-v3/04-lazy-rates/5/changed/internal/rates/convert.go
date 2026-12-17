package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table at most once for the life of the
// process. sync.OnceValues caches both results, so every caller gets the
// same table on success, or the same error if loading failed.
//
// The load is logged with a background context rather than a caller's:
// the result is shared process-wide, long after any single caller (and its
// context) may be gone, and loading must not be cancelled with one request.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()

	table, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "treasury rate table failed to load", "error", err)
		return Table{}, err
	}
	slog.Default().InfoContext(ctx, "treasury rate table loaded",
		"published", table.Published,
		"currency-count", len(table.perEUR))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate)
	return converted, nil
}
