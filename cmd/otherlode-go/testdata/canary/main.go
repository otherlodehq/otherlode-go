package main

import (
	"fmt"
	"os"

	_ "go.otherlode.dev/go/otherlode"

	"example.com/canary/names"
	_ "example.com/canary/order/a"
	_ "example.com/canary/order/b"
	_ "example.com/canary/order/z"
)

func main() {
	names.Run()
	for _, n := range names.Seen {
		fmt.Println("name", n)
	}
	if os.Getenv("CANARY_WAIT") != "" {
		select {}
	}
}
