package modern

import "testing"

func TestContexts(t *testing.T) {
	ctx := t.Context()
	_ = ctx
}

func BenchmarkSortedKeys(b *testing.B) {
	m := map[string]int{"a": 1, "b": 2}
	for b.Loop() {
		SortedKeys(m)
	}
}
