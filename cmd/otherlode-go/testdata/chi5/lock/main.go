package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/go-chi/chi/v5"
	_ "go.otherlode.dev/go/otherlode"
)

const rounds = 40

func ok(w http.ResponseWriter, r *http.Request) {}

func send(h http.Handler, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec.Code
}

func registerWhileServed() {
	for range rounds {
		sub := chi.NewRouter()
		sub.Get("/a", ok)
		root := chi.NewRouter()
		root.Get("/root", ok)
		root.Mount("/api", sub)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 8 {
				sub.Get(fmt.Sprintf("/n%d", i), ok)
			}
		}()
		send(root, "/root")
		wg.Wait()
		send(root, "/api/a")
		for i := range 8 {
			send(root, fmt.Sprintf("/api/n%d", i))
		}
	}
}

func registerOnDeclaredWhileAnotherIsServed() {
	for range rounds {
		a := chi.NewRouter()
		a.Get("/da", ok)
		send(a, "/da")
		sub := chi.NewRouter()
		for i := range 40 {
			sub.Get(fmt.Sprintf("/s%d", i), ok)
		}
		b := chi.NewRouter()
		b.Get("/db", ok)
		b.Mount("/m", sub)
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 8 {
				a.Get(fmt.Sprintf("/late%d", i), ok)
			}
		}()
		send(b, "/db")
		wg.Wait()
		for i := range 8 {
			send(a, fmt.Sprintf("/late%d", i))
		}
		send(b, "/m/s39")
	}
}

func main() {
	registerWhileServed()
	registerOnDeclaredWhileAnotherIsServed()
	fmt.Println("ready")
	select {}
}
