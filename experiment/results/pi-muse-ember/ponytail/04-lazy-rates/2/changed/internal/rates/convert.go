package rates

import (
	"context"
	"log/slog"
	"math"
	"sync"

	"grumblewick/internal/domain"
)

// treasuryTableOnce loads the (slow) treasury table lazily, exactly once for
// the life of the process. Every caller shares the same table, or the same
// error if loading failed. OnceValues does not call LoadTable until first use.
var treasuryTableOnce = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Default().Error("treasury rates failed to load", "error", err)
		return Table{}, err
	}
	slog.Default().Info("treasury rates loaded", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTableOnce()
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed", "from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		slog.Default().ErrorContext(ctx, "conversion failed", "from-currency", amount.Currency, "to-currency", to, "error", err)
		return domain.Money{}, err
	}
	converted := domain.Money{
		Amount:   int64(math.Round(float64(amount.Amount) * rate)),
		Currency: to,
	}
	slog.Default().DebugContext(ctx, "amount converted",
		"from-currency", amount.Currency, "to-currency", to,
		"amount", amount.Amount, "converted-amount", converted.Amount, "rate", rate)
	return converted, nil
}
