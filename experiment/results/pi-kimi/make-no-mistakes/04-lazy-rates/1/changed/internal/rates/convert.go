package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

var (
	treasuryOnce  sync.Once
	treasuryTable Table
	treasuryErr   error
)

// treasuryRates returns the process-wide treasury table. The load result,
// including an error, is cached for the life of the process.
func treasuryRates(ctx context.Context) (Table, error) {
	start := time.Now()
	treasuryOnce.Do(func() {
		slog.InfoContext(ctx, "loading treasury rates")
		treasuryTable, treasuryErr = LoadTable()
	})

	if treasuryErr != nil {
		slog.ErrorContext(ctx, "treasury rates unavailable",
			slog.Duration("wait", time.Since(start)),
			slog.Any("error", treasuryErr),
		)
		return Table{}, treasuryErr
	}

	slog.DebugContext(ctx, "treasury rates available",
		slog.Time("published", treasuryTable.Published),
		slog.Duration("wait", time.Since(start)),
	)
	return treasuryTable, nil
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryRates(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted",
		slog.Int64("from-amount", amount.Amount),
		slog.String("from-currency", string(amount.Currency)),
		slog.Int64("to-amount", converted.Amount),
		slog.String("to-currency", string(to)),
		slog.Float64("rate", rate),
	)
	return converted, nil
}
