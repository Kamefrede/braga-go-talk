// Package payments charges and refunds customer cards through a gateway.
package payments

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

var (
	ErrDeclined      = errors.New("payment declined")
	ErrNotFound      = errors.New("payment not found")
	ErrAlreadyRefund = errors.New("payment already refunded")
)

type Status string

const (
	StatusAuthorized Status = "authorized"
	StatusCaptured   Status = "captured"
	StatusRefunded   Status = "refunded"
)

type Payment struct {
	ID          string
	MerchantID  string
	CustomerID  string
	AmountCents int64
	Currency    string
	Status      Status
	CreatedAt   time.Time
}

type Gateway interface {
	Authorize(ctx context.Context, p Payment) (string, error)
	Capture(ctx context.Context, gatewayRef string, amountCents int64) error
	Refund(ctx context.Context, gatewayRef string, amountCents int64) error
}

type Store interface {
	Get(ctx context.Context, id string) (Payment, string, error)
	Save(ctx context.Context, p Payment, gatewayRef string) error
}

type Service struct {
	gateway Gateway
	store   Store
	logger  *slog.Logger
	now     func() time.Time
}

func NewService(gateway Gateway, store Store, logger *slog.Logger) *Service {
	return &Service{gateway: gateway, store: store, logger: logger, now: time.Now}
}

func (s *Service) Authorize(ctx context.Context, p Payment) (Payment, error) {
	start := s.now()
	ref, err := s.gateway.Authorize(ctx, p)
	if err != nil {
		s.logger.WarnContext(ctx, "authorization failed",
			"payment-id", p.ID,
			"merchant-id", p.MerchantID,
			"amount-cents", p.AmountCents,
			"error", err,
		)
		return Payment{}, fmt.Errorf("authorize %s: %w", p.ID, err)
	}
	p.Status = StatusAuthorized
	p.CreatedAt = start
	if err := s.store.Save(ctx, p, ref); err != nil {
		return Payment{}, fmt.Errorf("save %s: %w", p.ID, err)
	}
	s.logger.InfoContext(ctx, "payment authorized",
		"payment-id", p.ID,
		"gateway-ref", ref,
		slog.Duration("elapsed", s.now().Sub(start)),
	)
	return p, nil
}

func (s *Service) Refund(ctx context.Context, id string, amountCents int64) error {
	p, ref, err := s.store.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("load %s: %w", id, err)
	}
	if p.Status == StatusRefunded {
		return ErrAlreadyRefund
	}
	if amountCents > p.AmountCents {
		s.logger.WarnContext(ctx, "refund exceeds payment",
			"payment-id", id,
			"requested-cents", amountCents,
			"captured-cents", p.AmountCents,
		)
		return fmt.Errorf("refund %d > %d: %w", amountCents, p.AmountCents, ErrDeclined)
	}
	if err := s.gateway.Refund(ctx, ref, amountCents); err != nil {
		return fmt.Errorf("refund %s: %w", id, err)
	}
	p.Status = StatusRefunded
	if err := s.store.Save(ctx, p, ref); err != nil {
		return fmt.Errorf("save %s: %w", id, err)
	}
	s.logger.InfoContext(ctx, "payment refunded",
		slog.String("payment-id", id),
		slog.Int64("refunded-cents", amountCents),
		slog.String("currency", p.Currency),
	)
	return nil
}
