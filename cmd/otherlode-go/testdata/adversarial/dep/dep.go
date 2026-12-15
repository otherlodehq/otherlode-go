package dep

func Poke(v any) {
	if m, ok := v.(interface{ MA1() }); ok {
		m.MA1()
	}
	if m, ok := v.(interface{ MA2() }); ok {
		m.MA2()
	}
	if m, ok := v.(interface{ MA3() }); ok {
		m.MA3()
	}
	if m, ok := v.(interface{ MA4() }); ok {
		m.MA4()
	}
	if m, ok := v.(interface{ MC() }); ok {
		m.MC()
	}
	if m, ok := v.(interface{ MM() }); ok {
		m.MM()
	}
	if r, ok := v.(interface{ Run() }); ok {
		r.Run()
	}
	if m, ok := v.(interface{ M50() }); ok {
		m.M50()
	}
	if m, ok := v.(interface{ M54() }); ok {
		m.M54()
	}
	if m, ok := v.(interface{ M1() }); ok {
		m.M1()
	}
	if m, ok := v.(interface{ M2() }); ok {
		m.M2()
	}
	if m, ok := v.(interface{ M3() }); ok {
		m.M3()
	}
	if m, ok := v.(interface{ M4() }); ok {
		m.M4()
	}
	if m, ok := v.(interface{ M5() }); ok {
		m.M5()
	}
	if m, ok := v.(interface{ M6() }); ok {
		m.M6()
	}
	if m, ok := v.(interface{ M15() }); ok {
		m.M15()
	}
	if m, ok := v.(interface{ M25() }); ok {
		m.M25()
	}
	if m, ok := v.(interface{ M26() }); ok {
		m.M26()
	}
	if m, ok := v.(interface{ M27() }); ok {
		m.M27()
	}
	if m, ok := v.(interface{ M30() }); ok {
		m.M30()
	}
	if m, ok := v.(interface{ M33() }); ok {
		m.M33()
	}
	if m, ok := v.(interface{ M36() }); ok {
		m.M36()
	}
	if m, ok := v.(interface{ M37() }); ok {
		m.M37()
	}
	if m, ok := v.(interface{ M44() }); ok {
		m.M44()
	}
	if m, ok := v.(interface{ M45() }); ok {
		m.M45()
	}
	if m, ok := v.(interface{ M46() }); ok {
		m.M46()
	}
	if m, ok := v.(interface{ M47() }); ok {
		m.M47()
	}
	if m, ok := v.(interface{ M48() }); ok {
		m.M48()
	}
	if m, ok := v.(interface{ M49() }); ok {
		m.M49()
	}
}

type Box[X any] struct{ V X }

func (b Box[X]) Run() { Poke(b.V) }

func CallMk[B interface{ Run() }](f func() B) { f().Run() }

func Call(f func()) { f() }

func CallRunner(r interface{ Run() }) { r.Run() }

func Apply[X any](x X, f func(X)) { f(x) }

type Pair[K comparable, V any] struct {
	K K
	V V
}

func (p Pair[K, V]) Run() { Poke(p.K); Poke(p.V) }

type Kicks struct{}

func (Kicks) Kick() {}

type Kicker interface {
	Kick()
	MK()
}

func KickAll(k Kicker) { k.Kick(); k.MK() }

var Slot struct{ F func() }

func RunSlot() { Slot.F() }

var Ch = make(chan any, 1)

func Drain() { Poke(<-Ch) }

var Reg = map[string]any{}

func RunReg() { Poke(Reg["k"]) }
