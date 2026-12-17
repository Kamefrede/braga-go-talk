// Package ledger talks to the core ledger, which owns the authoritative
// balance of every account. Locally it reads from the in-memory store and
// waits a little to mimic the network round trip of the real service.
package ledger

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"grumblewick/internal/domain"
	"grumblewick/internal/store"
)

type Client struct {
	store   *store.Memory
	latency time.Duration
	log     *slog.Logger
}

func NewClient(st *store.Memory, latency time.Duration, log *slog.Logger) *Client {
	return &Client{store: st, latency: latency, log: log}
}

// Balance returns the ledger balance of one account. Each call is a separate
// round trip to the ledger.
func (c *Client) Balance(ctx context.Context, accountID string) (domain.Money, error) {
	start := time.Now()
	timer := time.NewTimer(c.latency)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return domain.Money{}, ctx.Err()
	case <-timer.C:
	}

	balance, err := c.store.Balance(accountID)
	if err != nil {
		return domain.Money{}, fmt.Errorf("ledger: balance of %s: %w", accountID, err)
	}
	c.log.DebugContext(ctx, "ledger balance fetched",
		slog.String("account-id", accountID),
		slog.Duration("round-trip", time.Since(start)),
	)
	return balance, nil
}
