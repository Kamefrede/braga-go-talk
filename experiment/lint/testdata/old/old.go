// Package old holds the pre-modern form of every pattern the lint config targets.
package old

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
)

// 1. Manual method check and path trimming.
func handleAccount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/accounts/")
	fmt.Fprint(w, id)
}

func handleTransfer(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		id, _ := strings.CutPrefix(r.URL.Path, "/transfers/")
		fmt.Fprint(w, id)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func Routes(mux *http.ServeMux) {
	mux.HandleFunc("/transfers/", handleTransfer)
	mux.HandleFunc("/accounts/", handleAccount)
}

// 2. sync.Once plus package variables.
var (
	cfgOnce sync.Once
	cfg     map[string]string
)

func Config() map[string]string {
	cfgOnce.Do(func() {
		cfg = map[string]string{"env": "dev"}
	})
	return cfg
}

// 3. Collecting map keys by hand, sorted and unsorted.
func SortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

type Balances map[string]int

func Keys(b Balances) []string {
	var keys []string
	for k := range b {
		keys = append(keys, k)
	}
	return keys
}

// 4. WaitGroup ceremony, Add(1) and Add(len) forms.
func FetchAll(urls []string) {
	var wg sync.WaitGroup
	for _, u := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = http.Get(u)
		}()
	}
	wg.Wait()
}

func FetchAllN(urls []string) {
	var wg sync.WaitGroup
	wg.Add(len(urls))
	for _, u := range urls {
		go func() {
			defer wg.Done()
			_, _ = http.Get(u)
		}()
	}
	wg.Wait()
}

// 7. errors.As with a pre-declared target.
type NotFoundError struct{ ID string }

func (e *NotFoundError) Error() string { return e.ID + " not found" }

func NotFoundID(err error) string {
	var nf *NotFoundError
	if errors.As(err, &nf) {
		return nf.ID
	}
	return ""
}

// 8. Pointer to a value: temp variable, and a ptr helper.
type Account struct{ Limit *int }

func NewAccount(limit int) Account {
	l := limit
	return Account{Limit: &l}
}

func ptr[T any](v T) *T { return &v }

func DefaultAccount() Account { return Account{Limit: ptr(100)} }

// 9. Third-party UUID module, and hand-rolled formatting.
func NewID() string { return uuid.NewString() }

func NewIDManual() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// House style: context variants and kebab-case keys.
func LogTransfer(ctx context.Context, from, to string, amount int) {
	slog.Info("transfer", "from-account", from, "amount", amount)
	slog.InfoContext(ctx, "transfer", "fromAccount", from)
	slog.InfoContext(ctx, "transfer", slog.String("to_account", to))
}
