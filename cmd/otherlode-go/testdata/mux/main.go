package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	_ "unsafe"

	"github.com/gorilla/mux"
	_ "go.otherlode.dev/go/otherlode"

	"example.com/muxapp/routes"
)

//go:linkname otherlodeHits github.com/gorilla/mux.otherlodeHits
var otherlodeHits [8192]uint64

var early = mux.NewRouter()

func init() {
	early.HandleFunc("/init", routes.Hello).Methods("GET")
}

type named struct{ http.Handler }

func wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) })
}

func send(h http.Handler, method, target string) int {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("X-A", "1")
	h.ServeHTTP(rec, req)
	return rec.Code
}

func concurrent() []*mux.Router {
	routers := make([]*mux.Router, 4)
	for g := range routers {
		routers[g] = mux.NewRouter()
		for k := range 8 {
			routers[g].HandleFunc(fmt.Sprintf("/conc%d/r%d", g, k), routes.Hello).Methods("GET")
		}
	}
	return routers
}

func main() {
	r := mux.NewRouter()
	r.MethodNotAllowedHandler = http.HandlerFunc(routes.Other)
	r.Use(routes.Mw)
	r.HandleFunc("/", routes.Hello).Methods("GET")
	r.HandleFunc("/exact", routes.Hello).Methods("GET")
	r.HandleFunc("/user/{id}", routes.Hello).Methods("GET")
	r.HandleFunc("/num/{id:[0-9]+}", routes.Hello).Methods("GET")
	r.PathPrefix("/files/").Handler(http.HandlerFunc(routes.Hello))
	r.HandleFunc("/ts/", routes.Hello).Methods("GET")
	r.HandleFunc("/m", routes.Other).Methods("GET", "HEAD")
	r.HandleFunc("/multi", routes.Other).Methods("GET", "POST")
	r.HandleFunc("/any", routes.Hello)
	r.HandleFunc("/q", routes.Hello).Queries("k", "v")
	r.Host("example.com").Path("/h").HandlerFunc(routes.Other)
	r.HandleFunc("/hd", routes.Hello).Headers("X-A", "1")
	r.HandleFunc("/fn", func(http.ResponseWriter, *http.Request) {}).Methods("GET")
	r.Handle("/wh", named{http.HandlerFunc(routes.Hello)}).Methods("GET")
	r.HandleFunc("/cors", routes.Hello).Methods("GET", "OPTIONS")
	r.HandleFunc("/dup", routes.Hello).Methods("GET")
	r.HandleFunc("/dup/", routes.Other).Methods("GET")
	api := r.PathPrefix("/api").Subrouter()
	api.Use(routes.Mw)
	api.HandleFunc("/items", routes.Hello).Methods("GET")
	api.HandleFunc("/items/{id}", routes.Other).Methods("POST")
	api.NotFoundHandler = http.HandlerFunc(routes.Other)
	api.MethodNotAllowedHandler = http.HandlerFunc(routes.Other)
	hs := r.Host("{sub}.example.com").Subrouter()
	hs.HandleFunc("/hs", routes.Hello).Methods("GET")
	plainSub := r.PathPrefix("/ps").Subrouter()
	plainSub.HandleFunc("/a", routes.Hello).Methods("GET")
	nested := mux.NewRouter()
	nested.HandleFunc("/nest/x", routes.Hello).Methods("GET")
	r.PathPrefix("/nest/").Handler(nested)
	wrapped := mux.NewRouter()
	wrapped.HandleFunc("/wrapped/x", routes.Hello).Methods("GET")
	r.PathPrefix("/wrapped/").Handler(wrap(wrapped))
	full := mux.NewRouter()
	full.HandleFunc("/y", routes.Other).Methods("GET")
	r.PathPrefix("/hx/").Handler(http.StripPrefix("/hx", full))

	nl := mux.NewRouter()
	nl.Path("/nilh").Methods("GET")

	m5 := mux.NewRouter()
	m5.PathPrefix("/api").Subrouter().HandleFunc("/items", routes.Hello).Methods("GET")

	c := mux.NewRouter()
	c.Use(mux.CORSMethodMiddleware(c))
	c.NotFoundHandler = http.HandlerFunc(routes.Other)
	c.MethodNotAllowedHandler = http.HandlerFunc(routes.Other)
	c.HandleFunc("/c", routes.Hello).Methods("GET")

	s := mux.NewRouter().StrictSlash(true)
	s.HandleFunc("/sa/", routes.Hello).Methods("GET")
	s.HandleFunc("/sb", routes.Hello).Methods("GET")

	u := mux.NewRouter()
	u.HandleFunc("/users/{id}", routes.Hello).Methods("POST")
	u.HandleFunc("/users/{id:[0-9]+}", routes.Other).Methods("GET")

	o := mux.NewRouter()
	o.HandleFunc("/p/{id}", routes.Hello).Methods("GET")
	std := http.NewServeMux()
	inside := mux.NewRouter()
	inside.HandleFunc("/z", routes.Hello).Methods("GET")
	std.Handle("/outer/", http.StripPrefix("/outer", inside))
	routers := concurrent()

	type req struct {
		h              http.Handler
		method, target string
	}
	counted := [][]req{
		{{r, "GET", "/"}}, {{r, "GET", "/exact"}, {r, "POST", "/exact"}}, {{r, "GET", "/user/42"}},
		{{r, "GET", "/num/7"}, {r, "GET", "/num/ab"}}, {{r, "GET", "/files/a/b"}, {r, "GET", "/files/"}}, {{r, "GET", "/ts/"}, {r, "GET", "/ts"}},
		{{r, "GET", "/m"}, {r, "HEAD", "/m"}}, {{r, "GET", "/multi"}, {r, "POST", "/multi"}}, {{r, "GET", "/any"}, {r, "PUT", "/any"}},
		{{r, "GET", "/q?k=v"}}, {{r, "GET", "http://example.com/h"}}, {{r, "GET", "/hd"}}, {{r, "GET", "/fn"}}, {{r, "GET", "/wh"}},
		{{r, "GET", "/cors"}, {r, "OPTIONS", "/cors"}}, {{r, "GET", "/dup"}}, {{r, "GET", "/dup/"}},
		{{r, "GET", "/api/items"}}, {{r, "POST", "/api/items/3"}}, {{r, "GET", "http://a.example.com/hs"}}, {{r, "GET", "/ps/a"}},
		{{r, "GET", "/nest/x"}}, {{r, "GET", "/wrapped/x"}}, {{r, "GET", "/hx/y"}},
		{{c, "GET", "/c"}}, {{s, "GET", "/sa/"}, {s, "GET", "/sa"}}, {{s, "GET", "/sb"}, {s, "GET", "/sb/"}},
		{{u, "POST", "/users/5"}}, {{u, "GET", "/users/5"}}, {{early, "GET", "/init"}}, {{std, "GET", "/outer/z"}},
	}
	code := 0
	for i, g := range counted {
		for j := range 3 + i {
			q := g[0]
			if j < len(g)-1 {
				q = g[j+1]
			}
			code = send(q.h, q.method, q.target)
		}
		fmt.Println(g[0].method, g[0].target, code)
	}
	for i, q := range []struct {
		h              http.Handler
		method, target string
	}{
		{nl, "GET", "/nilh"}, {r, "GET", "/api/zz"}, {m5, "PUT", "/api/items"},
	} {
		for range 2 + i {
			send(q.h, q.method, q.target)
		}
	}
	for _, q := range [][2]string{
		{"GET", "/nf/x"}, {"POST", "/user/1"}, {"GET", "/num/zz"}, {"GET", "/ps/zzz"},
	} {
		fmt.Println(q[0], q[1], send(r, q[0], q[1]))
	}
	for _, q := range []req{{c, "GET", "/zz"}, {c, "POST", "/c"}, {u, "GET", "/users/abc"}, {s, "GET", "/zz"}} {
		fmt.Println(q.method, q.target, send(q.h, q.method, q.target))
	}
	n := len(counted)
	for _, step := range []struct {
		do func()
		q  req
	}{
		{nil, req{o, "GET", "/p/5"}},
		{func() { o.HandleFunc("/late", routes.Hello).Methods("GET") }, req{o, "GET", "/late"}},
		{func() { o.PathPrefix("/lp").Handler(http.HandlerFunc(routes.Other)) }, req{o, "GET", "/lp/x"}},
	} {
		if step.do != nil {
			step.do()
		}
		n++
		for range 3 + n {
			code = send(step.q.h, step.q.method, step.q.target)
		}
		fmt.Println(step.q.method, step.q.target, code, 3+n)
	}
	var start, done sync.WaitGroup
	start.Add(1)
	for g, cr := range routers {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			for k := range 8 {
				for range g*8 + k + 1 {
					send(cr, "GET", fmt.Sprintf("/conc%d/r%d", g, k))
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
