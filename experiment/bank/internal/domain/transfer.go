package domain

import "time"

type Transfer struct {
	ID          string    `json:"id"`
	FromAccount string    `json:"from_account"`
	ToAccount   string    `json:"to_account"`
	Amount      Money     `json:"amount"`
	Memo        string    `json:"memo,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	// Fee and SettlesOn only apply to transfers between different customers.
	Fee       *Money     `json:"fee,omitempty"`
	SettlesOn *time.Time `json:"settles_on,omitempty"`
}

// StandardFee is the fee for sending money to another customer: half a
// percent, at least 0.25 and at most 25.00 in the transfer's currency.
func StandardFee(amount Money) Money {
	fee := max(25, min(amount.Amount/200, 2500))
	return Money{Amount: fee, Currency: amount.Currency}
}

// NextBusinessDay returns midnight UTC of the first weekday after t.
func NextBusinessDay(t time.Time) time.Time {
	day := t.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, 1)
	}
	return day
}
