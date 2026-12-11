package main

import (
	"errors"

	_ "go.otherlode.dev/go/otherlode"
)

func classify(n int) string {
	switch {
	case n < 0:
		return "negative"
	case n == 0:
		return "zero"
	}
	return "positive"
}

func step(name string) (int, error) {
	if name == "" {
		return 0, errors.New("empty name")
	}
	return len(name), nil
}

func load(name string) (int, error) {
	n, err := step(name)
	if err != nil {
		return 0, err
	}
	return n, nil
}

func pick(a, b chan int) int {
	select {
	case v := <-a:
		return v
	case v := <-b:
		return -v
	}
}

func sum(xs []int) int {
	total := 0
	for _, x := range xs {
		if x < 0 {
			total -= x
		}
		total += x
	}
	return total
}

func main() {
	a, b := make(chan int, 1), make(chan int, 1)
	a <- 1
	println(classify(0), classify(5), sum([]int{1, 2, 3}), pick(a, b))
	if _, err := load("x"); err != nil {
		println("failed")
	}
	println(sniff("x"))
	select {}
}

func sniff(b string) bool {
	if b == "\x89PNG" {
		return true
	}
	return false
}
