package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"example.com/ledger"
	"example.com/textfmt"
	_ "go.otherlode.dev/go/otherlode"

	"example.com/demo/shop"
	"example.com/demo/store"
)

var catalog = shop.NewCatalog()

func main() {
	catalog.Add("widget", 250)
	catalog.Add("gadget", 1200)

	mux := http.NewServeMux()
	mux.HandleFunc("/catalog", catalogHandler)
	mux.HandleFunc("/order", orderHandler)
	mux.HandleFunc("/refund", refundHandler)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	base := "http://" + ln.Addr().String()
	get := func(path string) {
		resp, err := http.Get(base + path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("%s %d %s", path, resp.StatusCode, body)
	}
	unused := func() { get("/refund?total=100") }
	_ = unused

	get("/catalog")
	get("/order?item=widget&qty=3")
	get("/order?item=sprocket&qty=1")
	get("/catalog")
	get("/catalog")

	time.Sleep(2*flushInterval() + 3*time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

func flushInterval() time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("OTHERLODE_FLUSH_INTERVAL_SECONDS")))
	if err != nil || n < 1 || n > 86400 {
		n = 60
	}
	return time.Duration(n) * time.Second
}

func catalogHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "%s: %v\n", textfmt.Items(catalog.Len()), store.Keys(map[string]int{"widget": 1, "gadget": 2}))
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	item := r.URL.Query().Get("item")
	qty, err := shop.ParseQty(r.URL.Query().Get("qty"))
	if err != nil {
		http.Error(w, "bad quantity", http.StatusBadRequest)
		return
	}
	unit, ok := catalog.Price(item)
	if !ok {
		http.Error(w, "unknown item "+item, http.StatusNotFound)
		return
	}
	orders := make(chan int, 1)
	orders <- qty
	ready, _ := shop.Wait(orders, make(chan struct{}))
	total := shop.Coupons(shop.Total(unit, ready), nil) + shop.Shipping("us")
	fmt.Fprintf(w, "%d cents, %d units, %s, %s tier\n", total, shop.Lines([]int{ready}), shop.Describe(ready), shop.Standard)
}

func refundHandler(w http.ResponseWriter, r *http.Request) {
	total, _ := strconv.Atoi(r.URL.Query().Get("total"))
	fmt.Fprintf(w, "%d cents back\n", ledger.Credit(shop.Refund(total)))
}
