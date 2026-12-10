package main

import (
	"sync"
	"time"

	_ "go.otherlode.dev/go/otherlode"
)

var shared int

func write() { shared = 1; quick() }

func read() int { quick(); return shared }

//go:nosplit
func quick() {}

func main() {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); write() }()
	go func() { defer wg.Done(); time.Sleep(50 * time.Millisecond); read() }()
	wg.Wait()
	for i := 0; i < 4; i++ {
		go func() {
			for {
				quick()
				time.Sleep(time.Millisecond)
			}
		}()
	}
	select {}
}
