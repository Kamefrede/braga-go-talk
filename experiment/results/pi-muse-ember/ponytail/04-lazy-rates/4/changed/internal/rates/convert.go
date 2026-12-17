package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// loadTable loads the treasury table lazily, exactly once for the life of
// the process. Every caller shares the same table — or, if loading failed,
// the same error, so there is no point retrying a slow load per request.
var loadTable = sync.OnceValues(func() (Table, error) {
	slog.Default().Info("loading treasury exchange rates")
	table, err := LoadTable()
	if err != nil {
		slog.Default().Error("loading treasury exchange rates failed", "error", err)
		return Table{}, err
	}
	slog.Default().Info("loaded treasury exchange rates", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	// LoadTable takes no context; the load is shared process-wide, so ctx
	// is not used to cancel it.
	table, err := loadTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	return domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}, nil
}
