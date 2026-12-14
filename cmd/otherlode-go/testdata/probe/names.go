package main

import "net/http"

func factory() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {}
}

func names(mux *http.ServeMux) {
	mux.Handle("/factory", factory())
	mux.Handle("/strip/", http.StripPrefix("/strip", http.HandlerFunc(hello)))
	mux.Handle("/maxbytes", http.MaxBytesHandler(http.HandlerFunc(hello), 10))
}
