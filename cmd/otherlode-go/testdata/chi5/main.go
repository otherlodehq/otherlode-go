package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	_ "unsafe"

	"github.com/go-chi/chi/v5"
	_ "go.otherlode.dev/go/otherlode"

	"example.com/chiapp/routes"
)

//go:linkname otherlodeHits github.com/go-chi/chi/v5.otherlodeHits
var otherlodeHits [8192]uint64

var early = chi.NewRouter()

func init() {
	early.Get("/init", routes.Hello)
}

type named struct{ http.Handler }

func wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) })
}

func send(h http.Handler, method, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Code
}

func concurrent() []*chi.Mux {
	routers := make([]*chi.Mux, 4)
	for g := range routers {
		routers[g] = chi.NewRouter()
		for k := range 8 {
			routers[g].Get(fmt.Sprintf("/conc%d/r%d", g, k), routes.Hello)
		}
	}
	return routers
}

func main() {
	r := chi.NewRouter()
	routes.Register(r)
	wrapped := chi.NewRouter()
	wrapped.Get("/x", routes.Hello)
	r.Mount("/wrapped", wrap(wrapped))
	full := chi.NewRouter()
	full.Get("/hx/y", routes.Other)
	r.Handle("/hx/*", full)
	r.Method("GET", "/nilh", nil)
	r.Method("GET", "/wh", named{http.HandlerFunc(routes.Hello)})
	r.Method("GET", "/fn", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	o := chi.NewRouter()
	o.Get("/p/{id}", routes.Hello)
	o.Get("/p/{name}", routes.Other)
	o.Get("/dup", routes.Hello)
	o.Handle("/vh", http.HandlerFunc(routes.Hello))
	o.Get("/hg", routes.Hello)
	o.Get("/hgb", routes.Hello)
	o.Handle("/hgb", http.HandlerFunc(routes.Other))
	o.Handle("/hga", http.HandlerFunc(routes.Other))
	o.Get("/hga", routes.Hello)
	vm := chi.NewRouter()
	vm.Get("/q", routes.Hello)
	o.Mount("/vm", vm)
	o3 := chi.NewRouter()
	o3.Mount("/vm", vm)

	never := chi.NewRouter()
	never.Get("/never", routes.Hello)

	std := http.NewServeMux()
	inside := chi.NewRouter()
	inside.Get("/z", routes.Hello)
	std.Handle("/outer/", http.StripPrefix("/outer", inside))
	routers := concurrent()

	type req struct {
		h              http.Handler
		method, target string
	}
	counted := [][]req{
		{{r, "GET", "/"}}, {{r, "GET", "/exact"}, {r, "HEAD", "/exact"}}, {{r, "GET", "/user/42"}},
		{{r, "GET", "/num/7"}, {r, "GET", "/num/ab"}}, {{r, "GET", "/files/a/b"}}, {{r, "GET", "/ts"}, {r, "GET", "/ts/"}},
		{{r, "GET", "/method"}}, {{r, "POST", "/mf"}}, {{r, "GET", "/handle"}, {r, "POST", "/handle"}}, {{r, "PUT", "/hf"}},
		{{r, "CONNECT", "/v/connect"}}, {{r, "DELETE", "/v/delete"}}, {{r, "HEAD", "/v/head"}}, {{r, "OPTIONS", "/v/options"}},
		{{r, "PATCH", "/v/patch"}}, {{r, "POST", "/v/post"}}, {{r, "PUT", "/v/put"}}, {{r, "TRACE", "/v/trace"}},
		{{r, "GET", "/with"}}, {{r, "GET", "/group"}}, {{r, "GET", "/api/items"}}, {{r, "POST", "/api/items/3"}}, {{r, "GET", "/api"}},
		{{r, "GET", "/sub/a"}}, {{r, "GET", "/sub"}}, {{r, "GET", "/mid/inner/deep"}}, {{r, "GET", "/mid/m"}},
		{{r, "GET", "/plain/a"}, {r, "GET", "/plain"}}, {{r, "GET", "/shape/a"}},
		{{r, "GET", "/wrapped/x"}}, {{r, "GET", "/hx/y"}}, {{r, "GET", "/wh"}}, {{r, "GET", "/fn"}},
		{{early, "GET", "/init"}}, {{std, "GET", "/outer/z"}},
	}
	code := 0
	for i, g := range counted {
		for j := range 33 + i {
			q := g[0]
			if j < len(g)-1 {
				q = g[j+1]
			}
			code = send(q.h, q.method, q.target)
		}
		fmt.Println(g[0].method, g[0].target, code)
	}
	for _, q := range [][2]string{
		{"GET", "/nf/x"}, {"POST", "/exact"}, {"GET", "/sub/zzz"}, {"GET", "/mid/inner/zzz"}, {"GET", "/nilh"}, {"GET", "/api/zz"},
	} {
		fmt.Println(q[0], q[1], send(r, q[0], q[1]))
	}
	n := len(counted)
	for _, step := range []struct {
		do func()
		q  req
	}{
		{nil, req{o, "GET", "/p/5"}},
		{nil, req{o, "GET", "/dup"}},
		{nil, req{o, "GET", "/vh"}},
		{nil, req{o, "GET", "/hg"}},
		{nil, req{o, "GET", "/hgb"}},
		{nil, req{o, "GET", "/hga"}},
		{nil, req{o, "GET", "/vm/q"}},
		{func() { o.Get("/dup", routes.Other) }, req{o, "GET", "/dup"}},
		{func() { o.Post("/vh", routes.Other) }, req{o, "POST", "/vh"}},
		{nil, req{o, "PUT", "/vh"}},
		{func() { o.Handle("/hg", http.HandlerFunc(routes.Other)) }, req{o, "GET", "/hg"}},
		{nil, req{o, "POST", "/hg"}},
		{func() { o.Get("/vm/*", routes.Other) }, req{o, "GET", "/vm/anything"}},
		{func() { o.Get("/late", routes.Hello) }, req{o, "GET", "/late"}},
		{nil, req{o3, "GET", "/vm/q"}},
	} {
		if step.do != nil {
			step.do()
		}
		n++
		for range 33 + n {
			code = send(step.q.h, step.q.method, step.q.target)
		}
		fmt.Println(step.q.method, step.q.target, code, 33+n)
	}
	var start, done sync.WaitGroup
	start.Add(1)
	for g, c := range routers {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			for k := range 8 {
				for range g*8 + k + 1 {
					send(c, "GET", fmt.Sprintf("/conc%d/r%d", g, k))
				}
			}
		}()
	}
	start.Done()
	done.Wait()
	fmt.Println("slots", otherlodeHits[0], otherlodeHits[1])
	fmt.Println("ready")
	select {}
}
