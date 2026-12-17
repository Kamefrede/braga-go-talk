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
// returns that same table, or the same error, to every later caller. Callers
// that arrive while the load is in progress wait for it to finish.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it is not tied to the context
	// of whichever request happened to trigger it.
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	elapsed := time.Since(start)
	if err != nil {
		log.ErrorContext(ctx, "loading treasury rate table failed; conversions are unavailable until restart",
			"duration", elapsed, "error", err)
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rate table loaded",
		"duration", elapsed, "published", table.Published.Format(time.DateOnly), "currency-count", len(table.perEUR))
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
		slog.Default().WarnContext(ctx, "no treasury rate for conversion",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, so >= catches overflow exactly.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "converted at treasury rate",
			"from-currency", amount.Currency, "to-currency", to, "rate", rate, "published", table.Published.Format(time.DateOnly))
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
