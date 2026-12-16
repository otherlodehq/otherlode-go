package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime/pprof"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	_ "go.otherlode.dev/go/otherlode"

	"example.com/ginapp/routes"
)

var early = gin.New()

func init() {
	early.GET("/init", routes.Hello)
}

func send(h http.Handler, method, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Code
}

func files() (dir, file string) {
	dir, err := os.MkdirTemp("", "ginapp")
	if err != nil {
		panic(err)
	}
	file = filepath.Join(dir, "favicon.ico")
	for _, f := range []string{file, filepath.Join(dir, "a.txt")} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			panic(err)
		}
	}
	return dir, file
}

func register(r *gin.Engine, dir, file string) {
	routes.Register(r, dir, file)
	r.StaticFileFS("/fs.txt", "a.txt", http.Dir(dir))
	r.GET("/wrapped", gin.WrapH(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
	func() {
		defer func() { recover() }()
		r.GET("/exact", routes.Other)
	}()
}

func concurrent() []*gin.Engine {
	engines := make([]*gin.Engine, 4)
	var start, done sync.WaitGroup
	start.Add(1)
	for g := range engines {
		engines[g] = gin.New()
		done.Add(1)
		go func(e *gin.Engine, g int) {
			defer done.Done()
			start.Wait()
			for k := range 8 {
				e.GET(fmt.Sprintf("/conc%d/r%d", g, k), routes.Hello)
			}
		}(engines[g], g)
	}
	start.Done()
	done.Wait()
	return engines
}

func profile(out string) {
	dir, file := files()
	f, err := os.Create(out)
	if err != nil {
		panic(err)
	}
	pprof.StartCPUProfile(f)
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		register(gin.New(), dir, file)
	}
	pprof.StopCPUProfile()
	f.Close()
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	if len(os.Args) == 3 && os.Args[1] == "profile" {
		profile(os.Args[2])
		return
	}
	dir, file := files()
	r := gin.New()
	r.HandleMethodNotAllowed = true
	register(r, dir, file)
	r.GET("/nilfn", nil)
	func() {
		defer func() { recover() }()
		r.GET("/none")
	}()
	r.GET("/hc", func(c *gin.Context) {
		c.Request.URL.Path = "/exact"
		r.HandleContext(c)
	})
	engines := concurrent()
	other := gin.New()
	other.GET("/shared", routes.Other)
	for _, q := range [][2]string{
		{"GET", "/exact"}, {"GET", "/sp/long"}, {"GET", "/sp/long"}, {"GET", "/sp/lo"}, {"GET", "/user/42"}, {"GET", "/files/a/b"},
		{"GET", "/users/profile/settings"}, {"GET", "/api/v1/items"}, {"POST", "/api/v1/items/7"},
		{"GET", "/any"}, {"POST", "/any"}, {"GET", "/match"}, {"POST", "/match"},
		{"GET", "/favicon.ico"}, {"HEAD", "/favicon.ico"}, {"GET", "/assets/a.txt"}, {"HEAD", "/assets/a.txt"}, {"GET", "/fs.txt"}, {"HEAD", "/fs.txt"},
		{"GET", "/wrapped"}, {"GET", "/shared"},
		{"GET", "/tsr/"}, {"GET", "/nope"}, {"POST", "/exact"}, {"GET", "/hc"},
	} {
		fmt.Println(q[0], q[1], send(r, q[0], q[1]))
	}
	for g, e := range engines {
		for k := range 8 {
			for range g*8 + k + 1 {
				send(e, "GET", fmt.Sprintf("/conc%d/r%d", g, k))
			}
		}
	}
	fmt.Println("GET /shared (other engine)", send(other, "GET", "/shared"))
	fmt.Println("GET /init", send(early, "GET", "/init"))
	fmt.Println("ready")
	select {}
}
