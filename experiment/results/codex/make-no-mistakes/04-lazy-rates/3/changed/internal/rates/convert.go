package rates

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"sync"

	"grumblewick/internal/domain"
)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.exactRate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	// Round the exact product once, with ties away from zero.
	var product, units, remainder big.Int
	product.Mul(product.SetInt64(amount.Amount), rate.Num())
	units.QuoRem(&product, rate.Denom(), &remainder)
	if remainder.Lsh(&remainder, 1).CmpAbs(rate.Denom()) >= 0 {
		units.Add(&units, big.NewInt(int64(product.Sign())))
	}
	if !units.IsInt64() {
		return domain.Money{}, errors.New("rates: converted amount overflows int64")
	}
	slog.DebugContext(ctx, "applied treasury rate", "from", amount.Currency, "to", to, "published", table.Published)
	return domain.Money{Amount: units.Int64(), Currency: to}, nil
}

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("treasury rate load failed", "error", err)
	} else {
		slog.Info("treasury rates loaded", "published", table.Published)
	}
	return table, err
})
