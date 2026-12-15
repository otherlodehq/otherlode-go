package main

import (
	"fmt"
	"time"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/tcallers/shop"
)

func main() {
	fmt.Println(shop.New().CalledByInternal())
	time.Sleep(time.Hour)
}
