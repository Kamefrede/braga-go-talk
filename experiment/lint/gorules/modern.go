//go:build ruleguard

package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

func manualRouting(m dsl.Matcher) {
	m.Import("net/http")
	m.Match(`$r.Method != $_`, `$r.Method == $_`, `switch $r.Method { $*_ }`).
		Where(m["r"].Type.Is("*http.Request")).
		Report(`put the method in the ServeMux pattern, e.g. "GET /items/{id}" (Go 1.22)`)
	m.Match(`strings.TrimPrefix($r.URL.Path, $_)`, `strings.CutPrefix($r.URL.Path, $_)`, `strings.Split($r.URL.Path, $_)`).
		Where(m["r"].Type.Is("*http.Request")).
		Report(`use a ServeMux wildcard, e.g. "GET /items/{id}", and r.PathValue("id") (Go 1.22)`)
}

func onceDo(m dsl.Matcher) {
	m.Match(`$once.Do($f)`).
		Where(m["once"].Type.Is("sync.Once") || m["once"].Type.Is("*sync.Once")).
		Report(`use sync.OnceValue, sync.OnceValues or sync.OnceFunc instead of sync.Once.Do (Go 1.21)`)
}

func benchN(m dsl.Matcher) {
	m.Import("testing")
	m.Match(`$b.N`).
		Where(m["b"].Type.Is("*testing.B")).
		Report(`use for b.Loop() { ... } instead of b.N (Go 1.24)`)
}

// $v must appear only in its declaration and in &$v. Moving $x down to the
// &$v site still changes behaviour when a statement in between changes what
// $x reads; ruleguard cannot see that. $*after swallows the rest of the
// block, so the rule reports at most one temporary per block.
func tempAddr(m dsl.Matcher) {
	m.Match(`$v := $x; $*mid; $_ = &$v; $*after`, `$v := $x; $*mid; $_, $_ = &$v, $_; $*after`).
		Where(!m["mid"].Contains(`$v`) && !m["after"].Contains(`$v`)).
		Report(`use new($x) instead of the temporary $v and &$v (Go 1.26)`)
}

// modernize's errorsastype flags errors.As only in an if condition. gogrep
// reads a $*_ after a case clause as part of that clause's body, so the
// trailing clauses are spelled the way gogrep spells a clause wildcard
// internally. Reports one errors.As per switch; skips switches with an init.
func errorsAsSwitch(m dsl.Matcher) {
	m.Import("errors")
	m.Match(`switch { $*_; case $*_, errors.As($err, &$v), $*_: $*_; case $*_: gogrep_body }`).
		Where(m["v"].Type.Implements("error")).
		At(m["v"]).
		Report(`use errors.AsType, which returns ($v, ok), instead of errors.As($err, &$v) (Go 1.26)`)
}

func handRolledUUID(m dsl.Matcher) {
	m.Match(`fmt.Sprintf($f, $*_)`).
		Where(m["f"].Text.Matches(`^"%[0-9]*x-%[0-9]*x-%[0-9]*x-%[0-9]*x-%[0-9]*x"$`)).
		Report(`use the standard library uuid package: uuid.New().String() (Go 1.27)`)
}
