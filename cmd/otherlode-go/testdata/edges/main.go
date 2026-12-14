package main

import (
	"fmt"
	"unsafe"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/edges/gen"
	"example.com/edges/hard"
	"example.com/edges/iface"
	"example.com/edges/out/mk"
	"example.com/edges/shape"
	"example.com/edges/util"
)

func main() {
	var s shape.Shape = shape.NewSquare(2)
	fmt.Println(shape.Describe(s))
	fmt.Println(gen.Parse("x"))
	fmt.Println(util.Map([]int{1, 2}, func(i int) string { return fmt.Sprint(i) }))
	fmt.Println(util.Sum(1, 2), util.AsmAdd(1, 2))
	var b util.Box[int]
	b.Add(3)
	b.Each(func(i int) { fmt.Println(i) })
	c := shape.Compound{Square: shape.NewSquare(3), Name: "c"}
	fmt.Println(c.Area(), c.Describe())
	fmt.Println(shape.Apply(c.Area), shape.Apply(shape.NewSquare(1).Area))
	shape.Fanout(3)
	area := (*shape.Square).Area
	fmt.Println(area(shape.NewSquare(4)))
	hardShapes()
	iface.Run()
	iface.Run2(mk.Make())
	select {}
}

func hardShapes() {
	fmt.Println(hard.Count(hard.List[int]{1}))
	fmt.Println(hard.Tags(struct {
		A int    `json:"a"`
		B string `json:"b,omitempty"`
	}{A: 1}))
	c := make(chan int, 1)
	hard.Send(c, 1)
	fmt.Println(hard.Recv(c))
	n := 7
	fmt.Println(hard.Addr(unsafe.Pointer(&n)) != 0)
	var o hard.Outer
	o.Inner = &hard.Inner{}
	fmt.Println(o.Deep())
	deep := o.Deep
	val := hard.Inner.Val
	fmt.Println(deep(), val(hard.Inner{}))
	var p hard.Pair[string, int]
	p.Set("k", 2)
	fmt.Println(p.Swap(func(k string, v int) int { return v }))
	fmt.Println(hard.Lined(), hard.Platform())
}
