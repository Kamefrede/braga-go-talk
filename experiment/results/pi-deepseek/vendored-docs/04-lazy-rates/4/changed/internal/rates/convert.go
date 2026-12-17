package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily, at most once for the lifetime of
// the process. Every caller receives the same table or the same load error.
var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Default().Info("loading treasury rates")
	table, err := LoadTable()
	if err != nil {
		slog.Default().Error("loading treasury rates failed",
			"error", err,
			"duration", time.Since(start))
		return Table{}, err
	}
	slog.Default().Info("treasury rates loaded",
		"published", table.Published.Format(time.DateOnly),
		"duration", time.Since(start))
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
		slog.Default().WarnContext(ctx, "currency conversion failed",
			"from-currency", amount.Currency,
			"to-currency", to,
			"error", err)
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from", amount,
		"to", converted,
		"rate", rate)
	return converted, nil
}
