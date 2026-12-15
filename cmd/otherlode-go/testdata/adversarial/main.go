package main

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/adversarial/dep"
	"example.com/adversarial/t"
	"example.com/adversarial/u"
)

var c1 t.Cell[t.T1]

func row1() { c1.Do() }

func row2() {
	var h t.HoldsCell
	h.C.Do()
}

var p3 t.Phantom[dep.Box[t.T3]]

func row3() { p3.Do() }

func callF[B interface{ Run() }](f func() B) { f().Run() }

func mk4() (b dep.Box[t.T4]) { return }

func row4() { callF(mk4) }

func zero[B interface{ Run() }]() {
	var b B
	b.Run()
}

func row5() { zero[dep.Box[t.T5]]() }

func callV[B interface{ Run() }](b B) { b.Run() }

var v6 dep.Box[t.T6]

func row6() { callV(v6) }

type E15 struct{ dep.Box[t.T15] }

var v15 E15

func row15() { dep.CallRunner(&v15) }

var c25 t.Cell[t.T25]

func row25() { dep.Call(c25.Do) }

var c26 t.Cell[t.T26]

func row26() { dep.Call(func() { c26.Do() }) }

func mk27() (b dep.Box[t.T27]) { return }

func row27() { dep.CallMk(mk27) }

var c30 t.Cell[t.T30]

func row30() { sync.OnceFunc(c30.Do)() }

type GA33[X any] = dep.Box[X]

var ga33 GA33[t.T33]

func row33() { ga33.Run() }

var v36 dep.Box[struct{ t.T36 }]

func row36() { v36.Run() }

var m37 = map[string]dep.Box[t.T37]{}

func row37() { m37["a"].Run() }

var c44 t.Cell[t.T44]

func row44() { dep.Apply(c44, t.Cell[t.T44].Do) }

type cell45 = t.Cell[t.T45]

var c45 cell45

func row45() { f := cell45.Do; f(c45) }

var v46 dep.Box[t.Cell[t.T46]]

func row46() { v46.V.Do() }

var v47 dep.Pair[t.T47, int]

func row47() { v47.Run() }

var c48 t.Cell[t.T48]

func row48(wg *sync.WaitGroup) {
	wg.Add(1)
	go func() { defer wg.Done(); c48.Do() }()
}

var c49 t.Cell[t.T49]

func row49() chan struct{} {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	context.AfterFunc(ctx, func() { c49.Do(); close(done) })
	cancel()
	return done
}

type fin9 struct{ b []byte }

func (f *fin9) finalize() { fin9Done <- struct{}{} }

var fin9Done = make(chan struct{}, 1)

func row9() {
	f := &fin9{b: make([]byte, 1<<10)}
	runtime.SetFinalizer(f, (*fin9).finalize)
}

type it12 struct{ xs []int }

func (i it12) all(yield func(int) bool) {
	for _, x := range i.xs {
		if !yield(x) {
			return
		}
	}
}

func row12() int {
	s := 0
	i := it12{[]int{1, 2}}
	for x := range i.all {
		s += x
	}
	return s
}

type k13 struct{ n int }

func (a k13) cmp(b k13) int { return a.n - b.n }

func row13() { slices.SortFunc([]k13{{2}, {1}}, k13.cmp) }

var vb50 dep.Box[t.T50]

var r50 interface{ Run() } = &vb50

func row50() { r50.Run() }

type E54 struct{ t.Cell[t.T54] }

var e54 E54

func row54() { e54.Do() }

type boxA1 = dep.Box[t.TA1]

func rowA1() { zero[boxA1]() }

type HA2 struct{ dep.Box[t.TA2] }

func rowA2() { zero[HA2]() }

func callV2[B interface{ Run() }](b B, n int) { b.Run() }

func mkA3() (b dep.Box[t.TA3], n int) { return }

func rowA3() { callV2(mkA3()) }

var pA4 u.Ph2[dep.Box[t.TA4]]

func rowA4() { pA4.Do() }

type K struct {
	dep.Kicks
	t.TK
}

func rowK() { dep.KickAll(&K{}) }

var tS t.TS

func rowS() { dep.Slot.F = tS.MS; dep.RunSlot() }

func rowD() {
	var d t.TD
	defer d.MD()
}

var once sync.Once

func rowO() {
	var o t.TO
	once.Do(o.MO)
}

var vbC dep.Box[t.TC]

func rowC() { dep.Ch <- &vbC; dep.Drain() }

var vbM dep.Box[t.TM]

func rowM() { dep.Reg["k"] = &vbM; dep.RunReg() }

func pickInit() func() { var i t.TI; return i.MI }

var fInit = pickInit()

func main() {
	rowA1()
	rowA2()
	rowA3()
	rowA4()
	rowK()
	rowS()
	rowD()
	rowO()
	rowC()
	rowM()
	fInit()
	row50()
	row54()
	row1()
	row2()
	row3()
	row4()
	row5()
	row6()
	row15()
	row25()
	row26()
	row27()
	row30()
	row33()
	row36()
	row37()
	row44()
	row45()
	row46()
	row47()
	var wg sync.WaitGroup
	row48(&wg)
	wg.Wait()
	<-row49()
	row9()
	for i := 0; i < 20; i++ {
		runtime.GC()
		select {
		case <-fin9Done:
			i = 100
		case <-time.After(20 * time.Millisecond):
		}
	}
	fmt.Println(row12(), t.F18(), t.X19, t.X20, t.F51(), t.Use52(), t.F61(), t.X63)
	row13()
	select {}
}
