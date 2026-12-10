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
	fmt.Fprintf(w, "%d items: %v\n", catalog.Len(), store.Keys(map[string]int{"widget": 1, "gadget": 2}))
}

func orderHandler(w http.ResponseWriter, r *http.Request) {
	item := r.URL.Query().Get("item")
	qty, _ := strconv.Atoi(r.URL.Query().Get("qty"))
	unit, ok := catalog.Price(item)
	if !ok {
		http.Error(w, "unknown item "+item, http.StatusNotFound)
		return
	}
	fmt.Fprintf(w, "%d cents\n", shop.Total(unit, qty))
}

func refundHandler(w http.ResponseWriter, r *http.Request) {
	total, _ := strconv.Atoi(r.URL.Query().Get("total"))
	fmt.Fprintf(w, "%d cents back\n", shop.Refund(total))
}
