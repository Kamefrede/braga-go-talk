package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// table loads the treasury rates lazily, at most once for the life of the
// process. Every caller sees the same table, or the same load error.
var table = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	t, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(context.Background(), "loading treasury rates failed",
			"duration", time.Since(start),
			"error", err,
		)
		return Table{}, err
	}
	slog.Default().InfoContext(context.Background(), "treasury rates loaded",
		"published", t.Published.Format(time.DateOnly),
		"duration", time.Since(start),
	)
	return t, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := table()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().WarnContext(ctx, "conversion rate unavailable",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted,
		"rate", rate,
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
