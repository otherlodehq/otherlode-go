package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gorilla/mux"
	_ "go.otherlode.dev/go/otherlode"
)

func ok(w http.ResponseWriter, r *http.Request) {}

func send(h http.Handler, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec.Code
}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/other", ok).Methods("GET")
	api := r.PathPrefix("/api").Handler(http.HandlerFunc(ok))
	api.Subrouter().HandleFunc("/x", ok).Methods("GET")
	fmt.Println("served", send(r, "/other"), send(r, "/api/x"), send(r, "/api"))
	fmt.Println("ready")
	select {}
}
