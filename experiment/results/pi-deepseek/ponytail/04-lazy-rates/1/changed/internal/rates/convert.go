package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var loadTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("failed to load treasury rates", "error", err)
		return Table{}, err
	}
	slog.Info("loaded treasury rates", "published", table.Published.Format("2006-01-02"))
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
	slog.DebugContext(ctx, "converted amount",
		"from-currency", amount.Currency,
		"to-currency", to,
		"rate", rate,
		"amount", amount.Amount,
		"converted", converted.Amount,
	)
	return converted, nil
}
