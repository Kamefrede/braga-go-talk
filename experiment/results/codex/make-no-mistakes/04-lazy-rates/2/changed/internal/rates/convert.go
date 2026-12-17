package rates

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"sync"

	"grumblewick/internal/domain"
)

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rates failed", "error", err)
	} else {
		slog.Info("treasury rates loaded", "published", table.Published)
	}
	return table, err
})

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
	slog.DebugContext(ctx, "treasury rate selected", "from-currency", string(amount.Currency), "to-currency", string(to))

	// Round the absolute value at half a minor unit, then restore the sign.
	var product, converted, remainder big.Int
	product.Mul(big.NewInt(amount.Amount), rate.Num())
	converted.QuoRem(product.Abs(&product), rate.Denom(), &remainder)
	if remainder.Lsh(&remainder, 1).Cmp(rate.Denom()) >= 0 {
		converted.Add(&converted, big.NewInt(1))
	}
	if amount.Amount < 0 {
		converted.Neg(&converted)
	}
	if !converted.IsInt64() {
		return domain.Money{}, errors.New("rates: converted amount overflows int64")
	}
	return domain.Money{Amount: converted.Int64(), Currency: to}, nil
}
