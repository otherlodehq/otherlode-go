package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func Hello(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

func Other(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }

func Mw(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { next.ServeHTTP(w, r) })
}

type Shape struct{ http.Handler }

func (Shape) Routes() []chi.Route                      { return nil }
func (Shape) Middlewares() chi.Middlewares             { return nil }
func (Shape) Match(*chi.Context, string, string) bool  { return false }
func (Shape) Find(*chi.Context, string, string) string { return "" }

func Register(r *chi.Mux) {
	r.Use(middleware.GetHead)
	r.Get("/", Hello)
	r.Get("/exact", Hello)
	r.Get("/user/{id}", Hello)
	r.Get("/num/{id:[0-9]+}", Hello)
	r.Get("/num/{id:[a-z]+}", Other)
	r.Get("/files/*", Hello)
	r.Get("/ts", Hello)
	r.Get("/ts/", Hello)
	r.Method("GET", "/method", http.HandlerFunc(Other))
	r.MethodFunc("POST", "/mf", Other)
	r.Handle("/handle", http.HandlerFunc(Hello))
	r.HandleFunc("/hf", Other)
	r.Connect("/v/connect", Hello)
	r.Delete("/v/delete", Hello)
	r.Head("/v/head", Hello)
	r.Options("/v/options", Hello)
	r.Patch("/v/patch", Hello)
	r.Post("/v/post", Hello)
	r.Put("/v/put", Hello)
	r.Trace("/v/trace", Hello)
	r.With(Mw).Get("/with", Hello)
	r.Group(func(g chi.Router) {
		g.Use(Mw)
		g.Get("/group", Other)
	})
	r.Route("/api", func(s chi.Router) {
		s.Get("/items", Hello)
		s.Post("/items/{id}", Other)
		s.Get("/", Other)
	})
	r.NotFound(Hello)
	r.MethodNotAllowed(Other)
	sub := chi.NewRouter()
	sub.Get("/a", Hello)
	sub.Get("/", Other)
	r.Mount("/sub", sub)
	inner := chi.NewRouter()
	inner.Get("/deep", Hello)
	mid := chi.NewRouter()
	mid.Mount("/inner", inner)
	mid.Get("/m", Other)
	r.Mount("/mid", mid)
	r.Mount("/plain", http.HandlerFunc(Hello))
	r.Mount("/shape", Shape{http.HandlerFunc(Other)})
}
