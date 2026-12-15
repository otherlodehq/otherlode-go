package main

import (
	"fmt"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/generics/dep"
	"example.com/generics/t"
)

var vb1 dep.MBox[t.T1]

func row1() { vb1.Run() }

type holder struct{ b dep.MBox[t.T2] }

func row2() {
	var h holder
	h.b.Run()
}

func mk3() (b dep.MBox[t.T3]) { return }

func row3() { mk3().Run() }

func row4() {
	var h t.Holder
	h.B.Run()
}

var vb5 dep.MBox[t.T5]

func row5() {
	var r dep.Runner = &vb5
	r.Run()
}

var vb6 dep.MBox[t.T6]

func row6() { dep.Take(&vb6) }

var vb7 dep.MBox[[]*t.T7]

func row7() {
	vb7.V = []*t.T7{new(t.T7)}
	vb7.Run()
}

var vb8 dep.MBox[dep.Wrap[t.T8]]

func row8() { vb8.Run() }

func g[X t.MI]() {
	var b dep.MBox[X]
	b.Run()
}

func row9() { g[t.T9]() }

type boxOf[X t.MI] struct{ b dep.MBox[X] }

func (x *boxOf[X]) run() { x.b.Run() }

var bo10 boxOf[t.T10]

func row10() { bo10.run() }

type embedded struct{ dep.MBox[t.T11] }

func row11() {
	var e embedded
	e.Run()
}

var vb12 dep.MBox[t.T12]

func row12() {
	f := vb12.Run
	f()
}

type pointer13 = *dep.MBox[t.T13]

var vb13 dep.MBox[t.T13]

func row13() { pointer13.Run(&vb13) }

var vb14 dep.MBox[t.T14]

func row14() { (*dep.MBox[t.T14]).Run(&vb14) }

var viaGeneric = dep.Use(t.T17{})

func main() {
	row1()
	row2()
	row3()
	row4()
	row5()
	row6()
	row7()
	row8()
	row9()
	row10()
	row11()
	row12()
	row13()
	row14()
	fmt.Println(t.Ticked, t.TickFn(), t.ForExpr(), t.Anon, viaGeneric)
	select {}
}
