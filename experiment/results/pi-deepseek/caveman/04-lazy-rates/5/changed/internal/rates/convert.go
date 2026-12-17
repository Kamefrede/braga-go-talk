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

func loadTableOnce(ctx context.Context) (Table, error) {
	tableOnce.Do(func() {
		table, tableErr = LoadTable()
		if tableErr != nil {
			slog.ErrorContext(ctx, "loading treasury rate table failed", "error", tableErr)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded",
			"published-date", table.Published.Format("2006-01-02"))
	})
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := loadTableOnce(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	converted := int64(math.Round(float64(amount.Amount) * rate))
	return domain.Money{Amount: converted, Currency: to}, nil
}
