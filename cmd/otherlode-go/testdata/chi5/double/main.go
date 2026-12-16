package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/go-chi/chi/v5"
	_ "go.otherlode.dev/go/otherlode"
)

func ok(w http.ResponseWriter, r *http.Request) {}

func send(h http.Handler, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec.Code
}

func main() {
	sub := chi.NewRouter()
	sub.Get("/a", ok)
	r := chi.NewRouter()
	r.Get("/other", ok)
	r.Mount("/one", sub)
	r.Mount("/two/", sub)
	fmt.Println("served", send(r, "/one/a"), send(r, "/two/a"), send(r, "/other"))
	fmt.Println("ready")
	select {}
}
