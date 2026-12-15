package t

import "example.com/adversarial/dep"

type T1 struct{ _ int }

func (T1) M1() {}

type T2 struct{ _ int }

func (T2) M2() {}

type T3 struct{ _ int }

func (T3) M3() {}

type T4 struct{ _ int }

func (T4) M4() {}

type T5 struct{ _ int }

func (T5) M5() {}

type T6 struct{ _ int }

func (T6) M6() {}

type T15 struct{ _ int }

func (T15) M15() {}

type T25 struct{ _ int }

func (T25) M25() {}

type T26 struct{ _ int }

func (T26) M26() {}

type T27 struct{ _ int }

func (T27) M27() {}

type T30 struct{ _ int }

func (T30) M30() {}

type T33 struct{ _ int }

func (T33) M33() {}

type T36 struct{ _ int }

func (T36) M36() {}

type T37 struct{ _ int }

func (T37) M37() {}

type T44 struct{ _ int }

func (T44) M44() {}

type T45 struct{ _ int }

func (T45) M45() {}

type T46 struct{ _ int }

func (T46) M46() {}

type T47 struct{ _ int }

func (T47) M47() {}

type T48 struct{ _ int }

func (T48) M48() {}

type T49 struct{ _ int }

func (T49) M49() {}

type Cell[X any] struct{ v X }

func (c Cell[X]) Do() { dep.Poke(c.v) }

type Phantom[X any] struct{ n int }

func (Phantom[X]) Do() {
	var b dep.Box[X]
	b.Run()
}

type HoldsCell struct{ C Cell[T2] }

type I18 interface{ m18() int }

type T18 struct{ _ int }

func (T18) m18() int { return 18 }

var I18v I18 = T18{}

var F18 = I18v.m18

type I19 interface{ m19() int }

type T19 struct{ _ int }

func (T19) m19() int { return 19 }

type S19 struct{ I19 }

var s19 = S19{T19{}}

var X19 = s19.m19()

type G20[X any] interface{ m20() X }

type T20 struct{ _ int }

func (T20) m20() int { return 20 }

var g20 G20[int] = T20{}

var X20 = g20.m20()

type T50 struct{ _ int }

func (T50) M50() {}

type T54 struct{ _ int }

func (T54) M54() {}

type I51 interface{ m51() int }

type G51[X any] struct{ x X }

func (G51[X]) m51() int { return 51 }

var i51 I51 = G51[int]{}

var F51 = i51.m51

type I52 interface{ m52() int }

type J52 interface{ I52 }

type T52 struct{ _ int }

func (T52) m52() int { return 52 }

var F52 = J52.m52

func Use52() int { return F52(T52{}) }

type I61 interface{ m61() int }

type Inner61 struct{ _ int }

func (Inner61) m61() int { return 61 }

type Outer61 struct{ Inner61 }

var i61 I61 = Outer61{}

var F61 = i61.m61

type I63 interface{ m63(n Num63) int }

type Num63 = int

type T63 struct{ _ int }

func (T63) m63(n int) int { return n }

var i63 I63 = T63{}

var X63 = i63.m63(63)

type TA1 struct{ _ int }

func (TA1) MA1() {}

type TA2 struct{ _ int }

func (TA2) MA2() {}

type TA3 struct{ _ int }

func (TA3) MA3() {}

type TA4 struct{ _ int }

func (TA4) MA4() {}

type TK struct{ _ int }

func (TK) MK() {}

type TS struct{ _ int }

func (TS) MS() {}

type TD struct{ _ int }

func (TD) MD() {}

type TO struct{ _ int }

func (TO) MO() {}

type TC struct{ _ int }

func (TC) MC() {}

type TM struct{ _ int }

func (TM) MM() {}

type TI struct{ _ int }

func (TI) MI() {}
