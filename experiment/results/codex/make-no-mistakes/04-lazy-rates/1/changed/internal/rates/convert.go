package rates

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"math/bits"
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
	if logger := slog.Default(); logger.Enabled(ctx, slog.LevelDebug) {
		logger.DebugContext(ctx, "treasury rate selected", "from-currency", amount.Currency, "to-currency", to, "rate", rate)
	}

	// Recover the feed's four decimal places before dividing. A floating
	// point cross-rate can move a half-cent just below the rounding point.
	fromRate := uint64(math.Round(table.perEUR[amount.Currency] * 10000))
	toRate := uint64(math.Round(table.perEUR[to] * 10000))
	magnitude := uint64(amount.Amount)
	if amount.Amount < 0 {
		magnitude = -magnitude
	}
	// Keep the full product even when only the quotient fits in int64.
	hi, lo := bits.Mul64(magnitude, toRate)
	if hi >= fromRate {
		return domain.Money{}, errOverflow
	}
	value, remainder := bits.Div64(hi, lo, fromRate)
	if value > 1<<63 {
		return domain.Money{}, errOverflow
	}
	if remainder >= fromRate-remainder {
		value++
	}
	if amount.Amount < 0 && value <= 1<<63 {
		return domain.Money{Amount: -int64(value), Currency: to}, nil
	}
	if value > math.MaxInt64 {
		return domain.Money{}, errOverflow
	}
	return domain.Money{Amount: int64(value), Currency: to}, nil
}

var errOverflow = errors.New("rates: converted amount exceeds int64 range")
