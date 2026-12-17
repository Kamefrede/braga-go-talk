package old

import (
	"context"
	"testing"
)

// 5. Background contexts in tests.
func TestContexts(t *testing.T) {
	ctx := context.Background()
	todo := context.TODO()
	cancelable, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, _, _ = ctx, todo, cancelable
}

// 6. b.N loops.
func BenchmarkSortedKeys(b *testing.B) {
	m := map[string]int{"a": 1, "b": 2}
	for i := 0; i < b.N; i++ {
		SortedKeys(m)
	}
}

func BenchmarkKeys(b *testing.B) {
	m := Balances{"a": 1, "b": 2}
	for range b.N {
		Keys(m)
	}
}
