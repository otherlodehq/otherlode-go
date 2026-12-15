package t

import "example.com/generics/dep"

type MI interface{ M() }

type Holder struct{ B dep.MBox[T4] }

type T1 struct{ _ int }

func (T1) M() {}

type T2 struct{ _ int }

func (T2) M() {}

type T3 struct{ _ int }

func (T3) M() {}

type T4 struct{ _ int }

func (T4) M() {}

type T5 struct{ _ int }

func (T5) M() {}

type T6 struct{ _ int }

func (T6) M() {}

type T7 struct{ _ int }

func (T7) M() {}

type T8 struct{ _ int }

func (T8) M() {}

type T9 struct{ _ int }

func (T9) M() {}

type T10 struct{ _ int }

func (T10) M() {}

type T11 struct{ _ int }

func (T11) M() {}

type T12 struct{ _ int }

func (T12) M() {}

type T13 struct{ _ int }

func (T13) M() {}

type T14 struct{ _ int }

func (T14) M() {}

type T17 struct{ _ int }

func (T17) String() string { return "T17" }

type ticker interface{ tick() int }

type clock struct{}

func (clock) tick() int { return 1 }

func newTicker() ticker { return clock{} }

var Ticked = newTicker().tick()

type tickerFn interface{ tickFn() int }

type clockFn struct{}

func (clockFn) tickFn() int { return 2 }

func newTickerFn() tickerFn { return clockFn{} }

var TickFn = newTickerFn().tickFn

type tickerExpr interface{ tickExpr() int }

type clockExpr struct{}

func (clockExpr) tickExpr() int { return 3 }

func newTickerExpr() tickerExpr { return clockExpr{} }

var TickExpr = tickerExpr.tickExpr

func ForExpr() int { return TickExpr(newTickerExpr()) }

type clockAnon struct{}

func (clockAnon) tickAnon() int { return 4 }

func newAnon() interface{ tickAnon() int } { return clockAnon{} }

var Anon = newAnon().tickAnon()
