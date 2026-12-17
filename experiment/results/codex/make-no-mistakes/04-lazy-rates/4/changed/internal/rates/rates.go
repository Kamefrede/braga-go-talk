// Package rates reads the exchange rates the treasury desk publishes every
// morning, quoted against the euro.
package rates

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"math/big"
	"strings"
	"time"

	"grumblewick/internal/domain"
)

//go:embed treasury.csv
var treasuryFeed string

// feedDelay stands in for fetching the feed from the treasury file share,
// which takes a while on a good day.
var feedDelay = 300 * time.Millisecond

type Table struct {
	Published time.Time
	perEUR    map[domain.Currency]*big.Rat
}

// LoadTable fetches and parses the treasury feed. It is slow.
func LoadTable() (Table, error) {
	time.Sleep(feedDelay)

	records, err := csv.NewReader(strings.NewReader(treasuryFeed)).ReadAll()
	if err != nil {
		return Table{}, fmt.Errorf("rates: reading treasury feed: %v", err)
	}
	if len(records) < 2 {
		return Table{}, fmt.Errorf("rates: treasury feed has no rates")
	}

	table := Table{perEUR: make(map[domain.Currency]*big.Rat)}
	for i := 1; i < len(records); i++ {
		row := records[i]
		currency, err := domain.ParseCurrency(row[0])
		if err != nil {
			return Table{}, fmt.Errorf("rates: line %d: %v", i+1, err)
		}
		rate, ok := new(big.Rat).SetString(row[1])
		if !ok || rate.Sign() <= 0 || strings.Contains(row[1], "/") {
			return Table{}, fmt.Errorf("rates: line %d: bad rate %q", i+1, row[1])
		}
		published, err := time.Parse(time.DateOnly, row[2])
		if err != nil {
			return Table{}, fmt.Errorf("rates: line %d: %v", i+1, err)
		}
		table.perEUR[currency] = rate
		table.Published = published
	}
	return table, nil
}

// Rate returns how many units of to one unit of from buys.
func (t Table) Rate(from, to domain.Currency) (float64, error) {
	rate, err := t.exactRate(from, to)
	if err != nil {
		return 0, err
	}
	value, _ := rate.Float64()
	return value, nil
}

func (t Table) exactRate(from, to domain.Currency) (*big.Rat, error) {
	fromRate, ok := t.perEUR[from]
	if !ok {
		return nil, fmt.Errorf("rates: no rate for %s: %w", from, domain.ErrUnknownCurrency)
	}
	toRate, ok := t.perEUR[to]
	if !ok {
		return nil, fmt.Errorf("rates: no rate for %s: %w", to, domain.ErrUnknownCurrency)
	}
	return new(big.Rat).Quo(toRate, fromRate), nil
}
