package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var (
	tableOnce sync.Once
	table     Table
	tableErr  error
)

func loadTableOnce() (Table, error) {
	tableOnce.Do(func() {
		table, tableErr = LoadTable()
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTableOnce()
	if err != nil {
		slog.Error("loading rate table failed", "error", err)
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}
	slog.DebugContext(ctx, "amount converted",
		"fromCurrency", amount.Currency,
		"to_currency", to,
		"rate", rate,
	)
	return converted, nil
}
