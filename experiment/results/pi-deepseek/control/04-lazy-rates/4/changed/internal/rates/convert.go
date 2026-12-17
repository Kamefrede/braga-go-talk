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
	tableOnce  sync.Once
	table      Table
	tableError error
)

// currentTable loads the treasury table the first time it is needed and
// returns the same table, or the same error, to every caller afterwards.
func currentTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		start := time.Now()
		slog.InfoContext(ctx, "loading treasury rates")
		table, tableError = LoadTable()
		if tableError != nil {
			slog.ErrorContext(ctx, "failed to load treasury rates",
				"error", tableError,
				"duration-ms", time.Since(start).Milliseconds(),
			)
			return
		}
		slog.InfoContext(ctx, "treasury rates loaded",
			"published", table.Published.Format(time.DateOnly),
			"duration-ms", time.Since(start).Milliseconds(),
		)
	})
	return table, tableError
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := currentTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"from-amount", amount.Amount,
		"to-amount", converted,
		"rate", rate,
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
