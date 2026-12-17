package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury rate table on first use and caches the
// result (table or error) for the life of the process, so LoadTable runs
// at most once however many goroutines call Convert concurrently.
//
// The load is process-scoped rather than request-scoped (and OnceValues
// takes no arguments), so it is logged with a background context instead
// of any single caller's, which may be cancelled.
var loadTable = sync.OnceValues(func() (Table, error) {
	ctx := context.Background()
	slog.InfoContext(ctx, "loading treasury rate table")
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(ctx, "loading treasury rate table failed", "error", err)
		return Table{}, err
	}
	slog.InfoContext(ctx, "loaded treasury rate table", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		// loadTable caches the failure, so every caller gets the same error.
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.DebugContext(ctx, "conversion failed", "from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"amount", amount.Amount, "converted-amount", converted.Amount, "rate", rate)
	return converted, nil
}
