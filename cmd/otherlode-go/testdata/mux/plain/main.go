package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gorilla/mux"
	_ "go.otherlode.dev/go/otherlode"
)

func ok(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := mux.NewRouter()
	r.HandleFunc("/a/{id}", ok).Methods("GET")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/a/1", nil))
	fmt.Println("served", rec.Code)
	fmt.Println("ready")
	select {}
}
