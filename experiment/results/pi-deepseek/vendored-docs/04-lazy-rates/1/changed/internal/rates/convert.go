package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable lazily loads the treasury feed once for the lifetime of the
// process, caching either the table or the error from the first attempt.
var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	duration := time.Since(start)
	if err != nil {
		slog.Error("loading treasury rates failed",
			slog.Duration("load-duration", duration),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	slog.Info("treasury rates loaded",
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Duration("load-duration", duration),
	)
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
		slog.WarnContext(ctx, "currency conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err,
		)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "currency converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
