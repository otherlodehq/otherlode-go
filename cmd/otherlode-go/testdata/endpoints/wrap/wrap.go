package wrap

import "net/http"

type handler struct{ next http.Handler }

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.next.ServeHTTP(w, r) }

// NewHandler is otelhttp.NewHandler-shaped.
func NewHandler(h http.Handler, op string) http.Handler { return &handler{h} }

// Mw is a closure middleware.
func Mw(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) })
}
