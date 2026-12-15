package p

import "unsafe"

type T struct{ n int }

func (t *T) mInc()    { t.n++ }
func (t T) mGet() int { return t.n }

type Box[E any] struct{ v []E }

func (b *Box[E]) mAdd(x E) { b.v = append(b.v, x); liveBoxAdd() }

func (b *Box[E]) mClosure() { func() { liveBoxClosure() }() }

func gen1[A any](x A) A { liveGen1(); return x }

func genClosure[A any](a A) { f := func() { liveGenClosure() }; f(); _ = a }

func seq(n int) func(func(int) bool) {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

func sLabels(n int) {
	if n > 5 {
		goto L2
	}
	return
L1:
	liveL1()
	goto L3
L2:
	liveL2()
	goto L1
L3:
	liveL3()
}

func sGotoDead(n int) {
	if n > 0 {
		goto done
	}
	goto done
	deadGoto()
done:
	liveGotoDone()
}

func sLiveForms(t *T) {
	defer liveDefer()
	go liveGo()
	f := t.mInc
	f()
	g := (*T).mInc
	g(t)
	func() { liveLit() }()
	defer func() { liveDeferLit() }()
}

func sDroppedForms(t *T) {
	if false {
		defer deadDefer()
		go deadGo()
		f := func() { deadLit() }
		f()
		g := (*T).mInc
		g(t)
		h := t.mInc
		h()
	}
}

func sAfterReturn() {
	return
	deadAfterReturn()
	defer deadAfterReturnDefer()
	go func() { deadAfterReturnGo() }()
}

func sSelect(c, d chan int) {
	select {
	case v := <-c:
		liveSel1(v)
	case d <- liveSelValue():
		liveSel2()
	default:
		liveSel3()
	}
}

func sTypeSwitch(x any) {
	switch v := x.(type) {
	case int:
		liveTS1(v)
	case string, bool:
		liveTS2()
	default:
		liveTS3()
	}
}

func sFall() {
	switch 2 {
	case 1:
		deadFall1()
	case 2:
		liveFall2()
		fallthrough
	case 3:
		liveFall3()
		fallthrough
	default:
		liveFall4()
	}
	switch 1 {
	case 1:
		liveFall5()
	case 2:
		deadFall6()
	}
	switch 5 {
	case 1:
		deadFall7()
	default:
		liveFall8()
	}
}

func sNonConstantCase(x int) {
	switch 2 {
	case x:
		liveNC1()
	case 2:
		liveNC2()
	case 3:
		lateNC3()
	}
}

func sInit() {
	if x := liveIf1(); true {
		liveIf2()
		_ = x
	}
	if y := liveIf3(); false {
		deadIf4(y)
	} else {
		liveIf5()
	}
	switch z := liveSw1(); 1 {
	case 1:
		liveSw2(z)
	case 2:
		deadSw3(z)
	}
	for i := liveFor1(); false; deadFor2() {
		deadFor3(i)
	}
	for i := 0; i < 2; liveFor4() {
		liveFor5(i)
		i++
	}
	switch liveTag() {
	case liveCase1():
		liveSw4()
	}
	for liveFor6() {
		break
	}
	for range liveRange() {
		liveFor7()
	}
}

func sShort(b bool) {
	if false && deadSC1() {
		deadSC2()
	}
	if true || deadSC3() {
		liveSC4()
	}
	if b && false {
		deadSC5()
	}
	if !(false && deadSC6()) {
		liveSC7()
	}
	if !(true || deadSC8()) {
		deadSC9()
	}
	if b || true {
		liveSC10()
	}
	if !!false {
		deadSC11()
	}
	if (false) && deadSC12() {
		deadSC13()
	}
	if (b && liveSC14()) || true {
		liveSC15()
	}
	if true && liveSC16() {
		liveSC17()
	}
	if false || liveSC18() {
		liveSC19()
	}
}

func sPanic1() {
	panic("x")
	deadPanic1()
}

func sPanic2() {
	(panic)("x")
	deadPanic2()
}

func sPanicShadow() {
	panic := func(string) {}
	panic("x")
	livePanicShadow()
}

func sPanicIf() {
	if true {
		panic("x")
	}
	deadPanicIf()
}

func sPanicBlock(b bool) {
	if b {
		panic("x")
	}
	livePanicBlock()
	{
		panic("y")

	}
	deadPanicBlock()
}

func sEmpty() {

	liveEmpty1()

	for {

		liveEmpty2()
	}
}

func sSizeof() (uintptr, int) {
	a := unsafe.Sizeof(func() { deadSz1() })
	b := len([1]func(){deadSz2})
	c := unsafe.Sizeof(deadSz3())
	return a, b + int(c)
}

func sGenCall() {
	_ = gen1(1)
	_ = gen1("s")
	genClosure(2)
	var b Box[int]
	b.mAdd(1)
	b.mClosure()
}

func sRange() {
	for i := range seq(3) {
		liveRg1(i)
		for j := range seq(2) {
			liveRg2(j)
		}
	}
	for range seq(1) {
		defer liveRg3()
		go liveRg4()
	}
}

func sMethods(t *T) int {
	t.mInc()
	return t.mGet()
}

var pkgClosure = func() { livePk1() }

var pkgStruct = struct{ f func() }{f: func() { livePk2() }}

func init() {
	liveInit1()
	func() { liveInit2() }()
}

func sGo(c chan int) {
	go func(x int) { liveGoArg(x) }(liveGoArgValue())
	defer func(x int) { liveDeferArg(x) }(liveDeferArgValue())
}

func sLabelLoops(n int) {
outer:
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if j > i {
				continue outer
			}
			liveLoop1()
			if i > 3 {
				break outer
			}
		}
	}
	liveLoop2()
}

func sSwitchClauses(x int) {
	switch {
	case x > 1:
		liveSwc1()
	case x < 0:
		liveSwc2()
		return
		deadSwc3()
	default:
		liveSwc4()
	}
}
