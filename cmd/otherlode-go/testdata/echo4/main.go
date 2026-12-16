package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	_ "unsafe"

	"github.com/labstack/echo/v4"
	_ "go.otherlode.dev/go/otherlode"

	"example.com/echoapp/routes"
)

//go:linkname otherlodeHits github.com/labstack/echo/v4.otherlodeHits
var otherlodeHits [8192]uint64

var early = echo.New()

func init() {
	early.GET("/init", routes.Hello)
}

func other(c echo.Context) error { return c.NoContent(200) }

func send(h http.Handler, method, target, host string) int {
	req := httptest.NewRequest(method, target, nil)
	if host != "" {
		req.Host = host
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func files() (dir, file string) {
	dir, err := os.MkdirTemp("", "echoapp")
	if err != nil {
		panic(err)
	}
	file = dir + "/favicon.ico"
	for _, f := range []string{file, dir + "/a.txt"} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			panic(err)
		}
	}
	return dir, file
}

func concurrent() []*echo.Echo {
	routers := make([]*echo.Echo, 4)
	var start, done sync.WaitGroup
	start.Add(1)
	for g := range routers {
		routers[g] = echo.New()
		done.Add(1)
		go func(e *echo.Echo, g int) {
			defer done.Done()
			start.Wait()
			for k := range 8 {
				e.GET(fmt.Sprintf("/conc%d/r%d", g, k), routes.Hello)
			}
		}(routers[g], g)
	}
	start.Done()
	done.Wait()
	return routers
}

func main() {
	dir, file := files()
	e := echo.New()
	e.Logger.SetOutput(io.Discard)
	routes.Register(e, dir, file)
	func() {
		defer func() { recover() }()
		(&echo.Router{}).Add("GET", "/panics", routes.Hello)
	}()
	e.FileFS("/fs.txt", "a.txt", os.DirFS(dir))
	e.StaticFS("/fsassets", os.DirFS(dir))
	e.GET("/wrapped", echo.WrapHandler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
	e.GET("/u/:name", other)
	e.GET("/dup", other)
	e.GET("/s/*", other)
	e.Router().Add("GET", "/ra", routes.Hello)
	e.Router().Add("GET", "/rnil", nil)
	e.GET("/nilfn", nil)
	e.GET("/hostshared", other)
	routers := concurrent()
	second := echo.New()
	second.GET("/shared", routes.Other)
	type req struct {
		h                    http.Handler
		method, target, host string
	}
	counted := [][]req{
		{{e, "GET", "/", ""}}, {{e, "GET", "/exact", ""}}, {{e, "GET", "/sp/long", ""}}, {{e, "GET", "/sp/lo", ""}},
		{{e, "GET", "/user/42", ""}}, {{e, "GET", "/files/a/b", ""}}, {{e, "GET", "/users/profile/settings", ""}},
		{{e, "GET", "/api/v1/items", ""}}, {{e, "POST", "/api/v1/items/7", ""}},
		{{e, "GET", "/api/v1/gany", ""}, {e, "POST", "/api/v1/gany", ""}}, {{e, "GET", "/api/v1/gassets/a.txt", ""}},
		{{e, "GET", "/any", ""}, {e, "POST", "/any", ""}}, {{e, "GET", "/match", ""}}, {{e, "POST", "/match", ""}},
		{{e, "GET", "/favicon.ico", ""}}, {{e, "GET", "/assets/a.txt", ""}}, {{e, "GET", "/fs.txt", ""}}, {{e, "GET", "/fsassets/a.txt", ""}},
		{{e, "GET", "/wrapped", ""}}, {{e, "GET", "/u/7", ""}}, {{e, "GET", "/dup", ""}}, {{e, "GET", "/s/a", ""}, {e, "GET", "/s/b/c", ""}},
		{{e, "GET", "/ra", ""}}, {{e, "PURGE", "/purge", ""}}, {{e, "GET", "/tslash/", ""}}, {{e, "GET", "/esc/:verb", ""}},
		{{e, "GET", "/act/5:cancel", ""}}, {{e, "GET", "/hostshared", ""}, {e, "GET", "/hostshared", "api.example.com"}},
		{{e, "GET", "/m405", ""}}, {{e, "GET", "/shared", ""}, {second, "GET", "/shared", ""}}, {{early, "GET", "/init", ""}},
		{{e, "GET", "/fsassets", ""}},
	}
	code := 0
	for i, g := range counted {
		for j := range 33 + i {
			r := g[0]
			if j < len(g)-1 {
				r = g[j+1]
			}
			code = send(r.h, r.method, r.target, r.host)
		}
		fmt.Println(g[0].method, g[0].target, code)
	}
	for _, q := range [][2]string{
		{"GET", "/nf/x"}, {"POST", "/m405"}, {"GET", "/grp/zzz"},
		{"GET", "/nope"}, {"POST", "/exact"}, {"OPTIONS", "/exact"}, {"GET", "/exact/"},
	} {
		fmt.Println(q[0], q[1], send(e, q[0], q[1], ""))
	}
	for g, r := range routers {
		for k := range 8 {
			for range g*8 + k + 1 {
				send(r, "GET", fmt.Sprintf("/conc%d/r%d", g, k), "")
			}
		}
	}
	fmt.Println("slots", otherlodeHits[0], otherlodeHits[1])
	fmt.Println("ready")
	select {}
}
