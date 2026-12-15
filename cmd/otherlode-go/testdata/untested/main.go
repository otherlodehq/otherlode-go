package main

import (
	"fmt"
	"os"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/untested/shop"
)

func main() {
	s := &shop.Service{}
	if err := s.Place("a"); err != nil {
		fmt.Println(err)
	}
	fmt.Println(shop.Total(1, 2))
	if len(os.Args) > 1 && os.Args[1] == "panic" {
		shop.Boom()
	}
	select {}
}
