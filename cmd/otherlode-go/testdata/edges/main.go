package main

import (
	"fmt"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/edges/gen"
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
	select {}
}
