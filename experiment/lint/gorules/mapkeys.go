//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func mapKeys(m dsl.Matcher) {
	m.Match(`for $k := range $m { $s = append($s, $k) }`).
		Where(m["m"].Type.Underlying().Is(`map[$_]$_`)).
		Report(`use slices.Collect(maps.Keys($m)), or slices.Sorted(maps.Keys($m))`)
}
