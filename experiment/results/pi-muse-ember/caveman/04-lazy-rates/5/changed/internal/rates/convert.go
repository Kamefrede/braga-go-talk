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

// treasury returns the rates table, loading it on first use. The load
// happens at most once for the life of the process: every caller shares
// the same table, or the same error if loading failed.
func treasury(ctx context.Context) (Table, error) {
	treasuryOnce.Do(func() {
		treasuryTable, treasuryErr = LoadTable()
		if treasuryErr != nil {
			slog.ErrorContext(ctx, "rates: loading treasury table failed", "error", treasuryErr)
			return
		}
		slog.InfoContext(ctx, "rates: treasury table loaded",
			"published", treasuryTable.Published.Format(time.DateOnly))
	})
	return treasuryTable, treasuryErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasury(ctx)
	if err != nil {
		return domain.Money{}, err
	}

	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
