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

// loadCachedTable loads the treasury table at most once per process. All
// callers receive the same table, or the same error if loading failed.
var loadCachedTable = sync.OnceValues(loadTableWithLogging)

func loadTableWithLogging() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.ErrorContext(context.Background(), "treasury rates load failed",
			slog.String("error", err.Error()),
			slog.Duration("duration", time.Since(start)),
		)
		return Table{}, err
	}
	slog.InfoContext(context.Background(), "treasury rates loaded",
		slog.Time("published", table.Published),
		slog.Duration("duration", time.Since(start)),
	)
	return table, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadCachedTable()
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s: %w", amount.Currency, to, err)
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		slog.String("from-currency", string(amount.Currency)),
		slog.String("to-currency", string(to)),
		slog.Int64("amount", amount.Amount),
		slog.Int64("converted", converted.Amount),
		slog.Float64("rate", rate),
	)
	return converted, nil
}
