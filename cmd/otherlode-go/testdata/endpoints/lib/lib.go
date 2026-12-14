package lib

import "net/http"

var Mux = http.NewServeMux()

type T struct{}

func (*T) ServeHTTP(w http.ResponseWriter, r *http.Request) {}

func Plain(w http.ResponseWriter, r *http.Request) {}

func Register() {
	Mux.HandleFunc("/l/func", Plain)
	Mux.Handle("/l/struct", &T{})
}

// Later returns a closure that registers. It is small enough to inline.
func Later(mux *http.ServeMux) func() {
	return func() { mux.HandleFunc("/l/later", Plain) }
}
