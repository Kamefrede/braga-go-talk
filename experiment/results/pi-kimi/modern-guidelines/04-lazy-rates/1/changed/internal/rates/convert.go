package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var loadTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	slog.Info("loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed",
			slog.Duration("duration", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}

	slog.Info("treasury rate table loaded",
		slog.Time("published", table.Published),
		slog.Duration("duration", time.Since(start)),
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
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.DebugContext(ctx, "amount converted",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("amount", amount.Amount),
		slog.Int64("converted-amount", converted),
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
