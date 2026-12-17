package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

var (
	tableMu     sync.Mutex
	tableLoaded bool
	table       Table
	tableErr    error
)

func loadedTable(ctx context.Context) (Table, error) {
	tableMu.Lock()
	defer tableMu.Unlock()
	if !tableLoaded {
		table, tableErr = LoadTable()
		tableLoaded = true
		slog.InfoContext(ctx, "treasury rate table loaded", "load-error", tableErr)
	}
	return table, tableErr
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	t, err := loadedTable(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := t.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	return domain.Money{Amount: int64(math.Round(float64(amount.Amount) * rate)), Currency: to}, nil
}
