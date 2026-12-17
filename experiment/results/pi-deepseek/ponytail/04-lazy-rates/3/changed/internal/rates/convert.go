package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var (
	tableOnce   sync.Once
	cachedTable Table
	cachedErr   error
)

func treasuryTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		log := slog.Default()
		log.InfoContext(ctx, "loading exchange rates")
		table, err := LoadTable()
		if err != nil {
			cachedErr = err
			log.ErrorContext(ctx, "loading exchange rates failed", "error", err)
			return
		}
		cachedTable = table
		log.InfoContext(ctx, "exchange rates loaded", "published", table.Published)
	})
	return cachedTable, cachedErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	converted := int64(math.Round(float64(amount.Amount) * rate))
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
	)
	return domain.Money{Amount: converted, Currency: to}, nil
}
