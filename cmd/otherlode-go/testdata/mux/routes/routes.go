package routes

import "net/http"

func Hello(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

func Other(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

func Mw(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

type Shape struct{ http.Handler }
