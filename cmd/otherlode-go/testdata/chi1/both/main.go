package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	_ "unsafe"

	chiold "github.com/go-chi/chi"
	chinew "github.com/go-chi/chi/v5"
	_ "go.otherlode.dev/go/otherlode"
)

//go:linkname oldHits github.com/go-chi/chi.otherlodeHits
var oldHits [8192]uint64

//go:linkname newHits github.com/go-chi/chi/v5.otherlodeHits
var newHits [8192]uint64

func ok(w http.ResponseWriter, r *http.Request) {}

func send(h http.Handler, target string) {
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
}

func main() {
	old := chiold.NewRouter()
	old.Get("/o/{id}", ok)
	old.Get("/o/never", ok)
	current := chinew.NewRouter()
	current.Get("/n/{id}", ok)
	current.Get("/n/never", ok)
	for range 3 {
		send(old, "/o/1")
	}
	for range 5 {
		send(current, "/n/1")
	}
	fmt.Println("slots", oldHits[0], oldHits[1], newHits[0], newHits[1])
	fmt.Println("ready")
	select {}
}
