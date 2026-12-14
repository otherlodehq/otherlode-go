package lib

import "net/http"

func Registerer(h http.HandlerFunc) func(*http.ServeMux) {
	return func(m *http.ServeMux) { m.Handle("/viaclosure", h) }
}
