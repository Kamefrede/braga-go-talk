package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily on first use and caches the
// result for the life of the process: every caller receives the same table,
// or the same error if loading failed. sync.OnceValues does not call
// LoadTable until the returned function is first invoked, so importing this
// package (and starting the server) does not pay the load cost.
var loadTable = sync.OnceValues(LoadTable)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rates unavailable", "error", err)
		return domain.Money{}, fmt.Errorf("rates: loading treasury rates: %w", err)
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err)
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate)
	return converted, nil
}
