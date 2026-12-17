package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury rate table the first time it is called and
// returns that same table, or the same error, on every call after that for the
// life of the process. Concurrent first callers wait for the single load.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rate table failed",
			"duration", time.Since(start), "error", err)
		return Table{}, err
	}
	slog.Info("treasury rate table loaded",
		"duration", time.Since(start),
		"published", table.Published.Format(time.DateOnly),
		"currency-count", len(table.perEUR))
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
		slog.WarnContext(ctx, "no treasury rate for conversion",
			"from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}
	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "converted at treasury rate",
			"from-currency", amount.Currency, "to-currency", to, "rate", rate,
			"amount", amount.Amount, "converted-amount", converted.Amount)
	}
	return converted, nil
}
