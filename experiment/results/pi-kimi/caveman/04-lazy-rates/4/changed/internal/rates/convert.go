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

func getTable(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		slog.InfoContext(ctx, "loading treasury rate table")
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rate table failed", "error", tableErr)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded", "published", table.Published)
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := getTable(ctx)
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
	slog.DebugContext(ctx, "amount converted", "from", amount, "to", converted, "rate", rate)
	return converted, nil
}
