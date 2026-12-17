package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasuryTable loads the treasury table the first time it is called and
// returns that same table, or that same error, on every later call. Callers
// that arrive while the load is in progress wait for it to finish.
//
// A failed load is not retried: the error is kept for the life of the process.
var treasuryTable = sync.OnceValues(func() (Table, error) {
	// The load is shared by every caller, so it runs under its own context
	// rather than the first caller's: a cancelled request must not leave a
	// cancellation error cached for everyone else.
	ctx := context.Background()
	log := slog.Default()

	log.InfoContext(ctx, "loading treasury rates")
	start := time.Now()
	table, err := LoadTable()
	if err != nil {
		log.ErrorContext(ctx, "loading treasury rates failed",
			slog.Duration("elapsed", time.Since(start)),
			slog.Any("error", err),
		)
		return Table{}, err
	}
	log.InfoContext(ctx, "treasury rates loaded",
		slog.Duration("elapsed", time.Since(start)),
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

	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.DebugContext(ctx, "amount converted at treasury rate",
		slog.Any("from", amount),
		slog.Any("to", converted),
		slog.Float64("rate", rate),
	)
	return converted, nil
}
