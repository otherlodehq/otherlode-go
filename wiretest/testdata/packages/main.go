package main

import (
	"math/rand/v2"
	"time"

	_ "go.otherlode.dev/go/otherlode"
)

func draw(r *rand.Rand, at time.Time) int {
	if at.IsZero() {
		return 0
	}
	return r.IntN(1)
}

func main() {
	println(draw(rand.New(rand.NewPCG(1, 2)), time.Unix(1, 0)))
	select {}
}
