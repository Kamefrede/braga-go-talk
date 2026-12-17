package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

type tableCache struct {
	once  sync.Once
	load  func() (Table, error)
	table Table
	err   error
}

var treasuryTable = tableCache{load: LoadTable}

func (c *tableCache) get(ctx context.Context) (Table, error) {
	c.once.Do(func() {
		c.table, c.err = c.load()
		if c.err != nil {
			slog.ErrorContext(ctx, "treasury rate table load failed", "error", c.err)
			return
		}
		slog.InfoContext(ctx, "treasury rate table loaded", "published", c.table.Published)
	})
	return c.table, c.err
}

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable.get(ctx)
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
