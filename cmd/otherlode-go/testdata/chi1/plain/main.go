package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi"
	_ "go.otherlode.dev/go/otherlode"
)

func ok(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := chi.NewRouter()
	r.Get("/a/{id}", ok)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("GET", "/a/1", nil))
	fmt.Println("served", rec.Code)
	fmt.Println("ready")
	select {}
}
