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

// treasuryTable loads the treasury table the first time it is called and
// returns that same table, or the same error, on every later call. Concurrent
// first callers wait for the single load to finish.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed; conversions will fail until restart",
			"error", err,
			"duration", time.Since(start),
		)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR),
		"duration", time.Since(start),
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
		return domain.Money{}, err
	}
	if amount.Currency == to {
		// Skip the float round trip so large amounts stay exact.
		return amount, nil
	}

	// Every supported currency has two decimal places, so the minor-unit
	// amount converts at the same rate as the major-unit one.
	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) is 2^63, which itself does not fit in an int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %v to %s overflows", amount, to)
	}

	result := domain.Money{Amount: int64(converted), Currency: to}
	slog.DebugContext(ctx, "amount converted at treasury rate",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
		"rates-published", table.Published.Format(time.DateOnly),
	)
	return result, nil
}
