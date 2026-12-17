// Package modern holds the modern form of every pattern, plus near-misses
// that the custom rules must leave alone.
package modern

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"sync"
	"uuid"
)

func handleAccount(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, r.PathValue("id"))
}

func Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /accounts/{id}", handleAccount)
}

var Config = sync.OnceValue(func() map[string]string {
	return map[string]string{"env": "dev"}
})

func SortedKeys(m map[string]int) []string { return slices.Sorted(maps.Keys(m)) }

type Balances map[string]int

func Keys(b Balances) []string { return slices.Collect(maps.Keys(b)) }

// Near-misses for the map-keys rule: values, filtered keys, slice indexes.
func Values(m map[string]int) []int {
	var vals []int
	for _, v := range m {
		vals = append(vals, v)
	}
	return vals
}

func PositiveKeys(m map[string]int) []string {
	var keys []string
	for k, v := range m {
		if v > 0 {
			keys = append(keys, k)
		}
	}
	return keys
}

func LoggedKeys(ctx context.Context, m map[string]int) []string {
	var keys []string
	for k := range m {
		slog.DebugContext(ctx, "key seen", "key", k)
		keys = append(keys, k)
	}
	return keys
}

func Indexes(s []string) []int {
	var idx []int
	for i := range s {
		idx = append(idx, i)
	}
	return idx
}

func FetchAll(urls []string) {
	var wg sync.WaitGroup
	for _, u := range urls {
		wg.Go(func() {
			_, _ = http.Get(u)
		})
	}
	wg.Wait()
}

type NotFoundError struct{ ID string }

func (e *NotFoundError) Error() string { return e.ID + " not found" }

func NotFoundID(err error) string {
	if nf, ok := errors.AsType[*NotFoundError](err); ok {
		return nf.ID
	}
	return ""
}

type Account struct{ Limit *int }

func NewAccount(limit int) Account { return Account{Limit: new(limit)} }

func DefaultAccount() Account { return Account{Limit: new(100)} }

func NewID() string { return uuid.New().String() }

func LogTransfer(ctx context.Context, from, to string, amount int) {
	slog.InfoContext(ctx, "transfer", "from-account", from, "amount", amount)
	slog.InfoContext(ctx, "transfer", slog.String("to-account", to))
}
