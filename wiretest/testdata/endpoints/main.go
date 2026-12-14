package main

import (
	"net/http"
	"net/http/httptest"
	"net/http/pprof"

	_ "go.otherlode.dev/go/otherlode"
)

func hello(w http.ResponseWriter, r *http.Request) {}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", hello)
	mux.HandleFunc("/static/", hello)
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	for _, target := range []string{"/orders/7", "/orders/8", "/static/a.css"} {
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
	}
	select {}
}
