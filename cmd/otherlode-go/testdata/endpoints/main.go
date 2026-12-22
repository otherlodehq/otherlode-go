package main

import (
	"expvar"
	"fmt"
	"net/http"
	"net/http/httptest"
	_ "net/http/pprof"
	"os"
	"sync"

	_ "go.otherlode.dev/go/otherlode"
	yaml "gopkg.in/yaml.v3"

	"example.com/endpoints/lib"
	"example.com/endpoints/wrap"
)

var _ = expvar.NewInt

func hello(w http.ResponseWriter, r *http.Request) {}

func generic[T any](w http.ResponseWriter, r *http.Request) {}

type controller[T any] struct{}

func (*controller[T]) list(w http.ResponseWriter, r *http.Request) {}

func (c *controller[T]) routes() {
	http.HandleFunc("/m/wrapped", c.list)
	http.HandleFunc("/m/genericclosure", func(w http.ResponseWriter, r *http.Request) {})
}

type mainT struct{}

func (mainT) ServeHTTP(w http.ResponseWriter, r *http.Request) {}

func (mainT) Method(w http.ResponseWriter, r *http.Request) {}

func get(mux *http.ServeMux, method, target, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if host != "" {
		req.Host = host
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func setup() {
	http.HandleFunc("/exact", hello)
	http.HandleFunc("GET /g", hello)
	http.HandleFunc("POST /p", hello)
	http.HandleFunc("/sub/", hello)
	http.HandleFunc("/w/{id}", hello)
	http.HandleFunc("/t/{rest...}", hello)
	http.HandleFunc("example.com/h", hello)
	http.HandleFunc("/dollar/{$}", hello)
	http.HandleFunc("/redir/", hello)
	http.HandleFunc("/viahandler", hello)
	http.Handle("/m/struct", &mainT{})
	http.HandleFunc("/m/value", mainT{}.Method)
	http.HandleFunc("/m/closure", func(w http.ResponseWriter, r *http.Request) {})
	http.HandleFunc("/m/generic", generic[int])
	(&controller[int]{}).routes()
	http.Handle("/m/otel", wrap.NewHandler(http.HandlerFunc(hello), "op"))
	http.Handle("/m/mw", wrap.Mw(http.HandlerFunc(hello)))
	lib.Register()
	lib.Later(lib.Mux)()
	yaml.Register(lib.Mux)
}

func serve() {
	setup()
	mux := http.DefaultServeMux
	for range 2 {
		get(mux, "GET", "/exact", "")
	}
	get(mux, "GET", "/sub/a", "")
	get(mux, "GET", "/sub/b/c", "")
	get(mux, "GET", "/w/1", "")
	get(mux, "GET", "/w/2", "")
	get(mux, "GET", "/t/a/b", "")
	get(mux, "GET", "/h", "example.com")
	get(mux, "GET", "/h", "other.example")
	get(mux, "GET", "/dollar/", "")
	get(mux, "GET", "/dollar/x", "")
	get(mux, "GET", "/g", "")
	get(mux, "HEAD", "/g", "")
	get(mux, "POST", "/p", "")
	get(mux, "GET", "/p", "")
	get(mux, "GET", "/redir", "")
	get(mux, "GET", "/nope", "")
	for range 3 {
		mux.Handler(httptest.NewRequest("GET", "/viahandler", nil))
	}
	get(mux, "GET", "/m/struct", "")
	get(mux, "GET", "/m/value", "")
	get(mux, "GET", "/m/closure", "")
	get(mux, "GET", "/m/otel", "")
	get(mux, "GET", "/m/mw", "")
	get(mux, "GET", "/debug/pprof/cmdline", "")
	get(mux, "GET", "/debug/vars", "")
	get(lib.Mux, "GET", "/l/func", "")
	get(lib.Mux, "GET", "/l/struct", "")
	get(lib.Mux, "GET", "/l/later", "")
	get(lib.Mux, "GET", "/y/func", "")
	get(lib.Mux, "GET", "/y/struct", "")
	for range 3 {
		m := http.NewServeMux()
		m.HandleFunc("/rep/a", hello)
		m.HandleFunc("POST /rep/b", hello)
		get(m, "GET", "/rep/a", "")
		get(m, "POST", "/rep/b", "")
	}
}

func overflow() {
	for i := range 9000 {
		http.HandleFunc(fmt.Sprintf("/o/%d", i), hello)
	}
	get(http.DefaultServeMux, "GET", "/o/1", "")
}

func concurrent() {
	setup()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 500 {
				get(http.DefaultServeMux, "GET", "/exact", "")
				get(http.DefaultServeMux, "GET", "/w/7", "")
				get(lib.Mux, "GET", "/l/func", "")
			}
		})
	}
	wg.Wait()
}

func behave() {
	setup()
	mux := http.DefaultServeMux
	for _, c := range [][3]string{
		{"GET", "/exact", ""}, {"HEAD", "/g", ""}, {"GET", "/p", ""}, {"GET", "/redir", ""}, {"GET", "/nope", ""},
		{"GET", "/h", "example.com"}, {"GET", "/dollar/x", ""}, {"GET", "/sub/a/b", ""},
	} {
		rec := get(mux, c[0], c[1], c[2])
		fmt.Println(c, rec.Code, rec.Header(), rec.Body.String())
	}
	for _, p := range []string{"/exact", "/sub/x", "/nope", "/redir"} {
		h, pat := mux.Handler(httptest.NewRequest("GET", p, nil))
		fmt.Printf("%s -> %T %q\n", p, h, pat)
	}
	try := func(name string, f func()) {
		defer func() { fmt.Println(name, "->", recover()) }()
		f()
	}
	try("nil handler", func() { http.Handle("/nilh", nil) })
	try("nil func", func() { http.HandleFunc("/nilf", nil) })
	try("empty", func() { http.HandleFunc("", hello) })
	try("bad pattern", func() { http.HandleFunc("GET", hello) })
	try("conflict", func() { http.HandleFunc("/w/{id}", hello) })
	try("conflict 2", func() { http.HandleFunc("/w/{name}", hello) })
	try("same pattern on a new mux", func() { http.NewServeMux().HandleFunc("/exact", hello) })
	fmt.Println("done")
}

func main() {
	mode := "serve"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	switch mode {
	case "serve":
		serve()
	case "overflow":
		overflow()
	case "concurrent":
		concurrent()
	case "panic":
		setup()
		http.HandleFunc("/boom", func(w http.ResponseWriter, r *http.Request) { panic("boom") })
		get(http.DefaultServeMux, "GET", "/boom", "")
	case "behave":
		behave()
		return
	}
	fmt.Println("ready")
	select {}
}
