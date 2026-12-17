package domain

import "time"

type AccountStatus string

const (
	StatusActive      AccountStatus = "active"
	StatusHibernating AccountStatus = "hibernating"
	StatusClosed      AccountStatus = "closed"
)

type Customer struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
}

type Account struct {
	ID         string        `json:"id"`
	CustomerID string        `json:"customer_id"`
	Nickname   string        `json:"nickname"`
	Balance    Money         `json:"balance"`
	Status     AccountStatus `json:"status"`
	OpenedAt   time.Time     `json:"opened_at"`
	// HibernatingSince is zero unless Status is StatusHibernating.
	HibernatingSince time.Time `json:"hibernating_since,omitzero"`
}

// WakeUpFee is what it costs to bring a hibernating account back to life.
// The goose does not work for free.
func (a Account) WakeUpFee() Money {
	return Money{Amount: 500, Currency: a.Balance.Currency}
}
