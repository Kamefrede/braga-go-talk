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
// returns the same table, or the same error, to every caller after that for
// the life of the process. Concurrent first callers block until the single
// load finishes. The load is deliberately not tied to any caller's context:
// its result is shared, so one request going away must not poison it for the
// rest.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	log := slog.Default()
	log.Info("loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed; conversions are unavailable until restart",
			slog.Duration("duration", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	log.Info("treasury rate table loaded",
		slog.Duration("duration", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)),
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

	converted := math.Round(float64(amount.Amount) * rate)
	if converted >= math.MaxInt64 || converted <= math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}

	return domain.Money{Amount: int64(converted), Currency: to}, nil
}
