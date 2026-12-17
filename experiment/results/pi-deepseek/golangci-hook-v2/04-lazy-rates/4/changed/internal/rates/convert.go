package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury feed at most once for the life of the
// process. Every caller receives the same table or the same error.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Default().ErrorContext(context.Background(), "loading treasury rates failed",
			slog.String("error", err.Error()),
			slog.Duration("duration", time.Since(start)),
		)
		return Table{}, err
	}
	slog.Default().InfoContext(context.Background(), "treasury rates loaded",
		slog.Time("published", table.Published),
		slog.Duration("duration", time.Since(start)),
	)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.Default().DebugContext(ctx, "currency converted",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("amount", amount.Amount),
		slog.Int64("converted", converted),
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
