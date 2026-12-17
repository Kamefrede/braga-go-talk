package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily, on first use, and at most
// once for the life of the process. sync.OnceValues blocks concurrent
// callers until the first load finishes, then gives every caller the
// same Table and, if loading failed, the same error.
var loadTable = sync.OnceValues(LoadTable)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
	if err != nil {
		slog.ErrorContext(ctx, "treasury rates unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.ErrorContext(ctx, "conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"amount", amount.Amount,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted.Amount,
		"rate", rate,
		"rates-published", table.Published,
	)
	return converted, nil
}
