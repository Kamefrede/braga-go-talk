package rates

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"strconv"
	"sync"

	"grumblewick/internal/domain"
)

var treasuryTable = sync.OnceValues(func() (Table, error) {
	table, err := LoadTable()
	if err != nil {
		slog.Error("loading treasury rates failed", "error", err)
		return Table{}, err
	}
	slog.Info("treasury rates loaded", "published", table.Published)
	return table, nil
})

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit. Ties round away from zero.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasuryTable()
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}
	slog.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate)

	// Use the decimal quotes directly so binary floating-point error cannot
	// move a half-unit across the rounding boundary.
	fromRate, okFrom := decimalQuote(table.perEUR[amount.Currency])
	toRate, okTo := decimalQuote(table.perEUR[to])
	if !okFrom || !okTo {
		return domain.Money{}, errors.New("rates: invalid treasury quote")
	}
	value := new(big.Rat).SetInt64(amount.Amount)
	value.Mul(value, toRate).Quo(value, fromRate)
	rounded, err := strconv.ParseInt(value.FloatString(0), 10, 64)
	if err != nil {
		return domain.Money{}, errors.New("rates: converted amount out of range")
	}
	return domain.Money{Amount: rounded, Currency: to}, nil
}

func decimalQuote(rate float64) (*big.Rat, bool) {
	return new(big.Rat).SetString(strconv.FormatFloat(rate, 'f', -1, 64))
}
