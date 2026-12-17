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

// treasuryTable loads the treasury rate table the first time it is called and
// hands every caller, concurrent or later, that same table, or the same error
// if loading failed. The table is never reloaded for the life of the process.
// sync.OnceValues also re-panics on every call if LoadTable panics, rather than
// returning a zero table.
var treasuryTable = sync.OnceValues(loadTableLogged)

func loadTableLogged() (Table, error) {
	log := slog.Default()
	log.Info("loading treasury rate table")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed; conversions will fail until restart",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err))
		return Table{}, err
	}
	log.Info("treasury rate table loaded",
		slog.Duration("elapsed", time.Since(start)),
		slog.String("published", table.Published.Format(time.DateOnly)),
		slog.Int("currency-count", len(table.perEUR)))
	return table, nil
}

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
	// float64(math.MaxInt64) is exactly 2^63, which does not fit in an int64,
	// so the bound is exclusive. The comparison also rejects NaN.
	if !(math.Abs(converted) < math.MaxInt64) {
		return domain.Money{}, fmt.Errorf("rates: converting %v to %s overflows", amount, to)
	}

	result := domain.Money{Amount: int64(converted), Currency: to}
	// Check the level first so the hot path doesn't format amounts that are
	// then thrown away.
	if log := slog.Default(); log.Enabled(ctx, slog.LevelDebug) {
		log.DebugContext(ctx, "amount converted at treasury rate",
			slog.String("from", amount.String()),
			slog.String("to", result.String()),
			slog.Float64("rate", rate))
	}
	return result, nil
}
