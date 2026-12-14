package main

import (
	"fmt"
	"net/http"

	_ "go.otherlode.dev/go/otherlode"
)

func hello(w http.ResponseWriter, r *http.Request) {}

func main() {
	for i := range 8300 {
		http.HandleFunc(fmt.Sprintf("/r/%d", i), hello)
	}
	select {}
}
