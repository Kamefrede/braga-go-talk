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
		slog.Info("loaded treasury rates", "published", table.Published)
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
	if slog.Default().Enabled(ctx, slog.LevelDebug) {
		slog.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate.RatString())
	}

	// Round the exact quotient to the nearest minor unit, ties away from zero.
	var numerator, rounded, remainder big.Int
	numerator.Mul(big.NewInt(amount.Amount), rate.Num())
	rounded.QuoRem(&numerator, rate.Denom(), &remainder)
	remainder.Abs(&remainder)
	if remainder.Lsh(&remainder, 1).Cmp(rate.Denom()) >= 0 {
		rounded.Add(&rounded, big.NewInt(int64(numerator.Sign())))
	}
	if !rounded.IsInt64() {
		return domain.Money{}, errors.New("rates: converted amount out of range")
	}
	return domain.Money{Amount: rounded.Int64(), Currency: to}, nil
}
