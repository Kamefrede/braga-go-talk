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

// treasuryTable loads the table on first use and hands every caller the same
// table, or the same error, for the life of the process.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rates failed", "error", err, "duration", time.Since(start))
		return Table{}, err
	}
	slog.Info("treasury rates loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration", time.Since(start))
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
		return domain.Money{}, err
	}
	// All supported currencies have two-decimal minor units, so the rate applies directly.
	converted := math.Round(float64(amount.Amount) * rate)
	if math.Abs(converted) >= math.MaxInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	slog.DebugContext(ctx, "amount converted at treasury rate",
		"from-currency", amount.Currency, "to-currency", to, "rate", rate)
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
