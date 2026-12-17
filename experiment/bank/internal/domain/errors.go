package domain

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrAccountNotFound   = errors.New("account not found")
	ErrAccountClosed     = errors.New("account closed")
	ErrCustomerNotFound  = errors.New("customer not found")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrCurrencyMismatch  = errors.New("currency mismatch")
	ErrSameAccount       = errors.New("source and destination are the same account")
	ErrUnknownCurrency   = errors.New("unknown currency")
	ErrInvalidAmount     = errors.New("amount must be positive")
)

// AccountHibernatingError is returned for accounts that have been dormant
// long enough to be put to sleep. They can be woken up for a fee.
type AccountHibernatingError struct {
	AccountID string
	Since     time.Time
	WakeUpFee Money
}

func (e *AccountHibernatingError) Error() string {
	return fmt.Sprintf("account %s has been hibernating since %s", e.AccountID, e.Since.Format(time.DateOnly))
}
