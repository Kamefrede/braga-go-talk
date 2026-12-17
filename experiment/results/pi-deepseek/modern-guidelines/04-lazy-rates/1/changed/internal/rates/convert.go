package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table once for the life of the process and
// returns the same table or error to every caller.
var loadTable = sync.OnceValues(func() (Table, error) {
	log := slog.Default()
	start := time.Now()
	log.Info("loading treasury rate table")

	table, err := LoadTable()
	if err != nil {
		log.Error("loading treasury rate table failed", "error", err, "duration", time.Since(start))
		return Table{}, err
	}

	log.Info("treasury rate table loaded", "published", table.Published, "duration", time.Since(start))
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTable()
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
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"amount", amount.Amount,
		"converted-amount", converted.Amount,
		"rate", rate,
	)
	return converted, nil
}
