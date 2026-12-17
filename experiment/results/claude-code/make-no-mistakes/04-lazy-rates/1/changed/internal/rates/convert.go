package rates

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"grumblewick/internal/domain"
)

// treasury is the process-wide treasury rate table. It is loaded the first
// time a conversion needs it, never again after that.
var treasury = newLazyTable(LoadTable)

// Convert converts amount into currency to at the treasury rate, rounding to
// the nearest minor unit.
func Convert(ctx context.Context, amount domain.Money, to domain.Currency) (domain.Money, error) {
	table, err := treasury.get(ctx)
	if err != nil {
		return domain.Money{}, err
	}
	rate, err := table.Rate(amount.Currency, to)
	if err != nil {
		return domain.Money{}, err
	}

	converted := math.Round(float64(amount.Amount) * rate)
	// float64(math.MaxInt64) rounds up to 2^63, so anything at or beyond it
	// (or below -2^63) does not fit in an int64.
	if converted >= math.MaxInt64 || converted < math.MinInt64 {
		return domain.Money{}, fmt.Errorf("rates: converting %s to %s overflows", amount, to)
	}
	return domain.Money{Amount: int64(converted), Currency: to}, nil
}

// lazyTable loads a Table on first use, exactly once, and hands every caller
// the same Table, or the same error if loading failed.
type lazyTable struct {
	load  func() (Table, error)
	once  sync.Once
	done  chan struct{} // closed once table and err are set
	table Table
	err   error
}

func newLazyTable(load func() (Table, error)) *lazyTable {
	return &lazyTable{load: load, done: make(chan struct{})}
}

// get returns the table, starting the load if nobody has yet. The load runs
// independently of any caller, so a caller whose ctx ends stops waiting and
// gets ctx.Err() without cancelling the load for everyone else.
func (l *lazyTable) get(ctx context.Context) (Table, error) {
	// Fast path once loaded, so a finished load always wins over a done ctx.
	select {
	case <-l.done:
		return l.table, l.err
	default:
	}

	l.once.Do(func() {
		logCtx := context.WithoutCancel(ctx)
		go l.run(logCtx)
	})

	select {
	case <-l.done:
		return l.table, l.err
	case <-ctx.Done():
		return Table{}, fmt.Errorf("rates: waiting for treasury rate table: %w", ctx.Err())
	}
}

func (l *lazyTable) run(ctx context.Context) {
	log := slog.Default()
	start := time.Now()
	log.InfoContext(ctx, "loading treasury rate table")

	defer close(l.done)
	defer func() {
		// A panic here would take down the whole process, since no caller
		// is on this goroutine's stack; report it as the load error instead.
		if v := recover(); v != nil {
			l.table, l.err = Table{}, fmt.Errorf("rates: loading treasury rate table panicked: %v", v)
			log.ErrorContext(ctx, "treasury rate table load panicked",
				"panic-value", v, "duration-ms", time.Since(start).Milliseconds(), "error", l.err)
		}
	}()

	l.table, l.err = l.load()
	if l.err != nil {
		log.ErrorContext(ctx, "treasury rate table load failed; conversions will fail until restart",
			"duration-ms", time.Since(start).Milliseconds(), "error", l.err)
		return
	}
	log.InfoContext(ctx, "treasury rate table loaded",
		"duration-ms", time.Since(start).Milliseconds(),
		"published", l.table.Published.Format(time.DateOnly),
		"currency-count", len(l.table.perEUR))
}
