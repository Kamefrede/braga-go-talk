package rates

import (
	"context"
	"errors"

	"grumblewick/internal/domain"
)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	// TODO: implement
	return domain.Money{}, errors.ErrUnsupported
}
