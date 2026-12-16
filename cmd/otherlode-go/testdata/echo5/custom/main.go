package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v5"
	_ "go.otherlode.dev/go/otherlode"
)

type myRouter struct{ echo.Router }

func ok(c *echo.Context) error { return c.NoContent(200) }

func send(h http.Handler, target string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", target, nil))
	return rec.Code
}

func main() {
	custom := echo.NewWithConfig(echo.Config{Router: &myRouter{echo.NewRouter(echo.RouterConfig{})}})
	custom.GET("/c", ok)
	plain := echo.New()
	plain.GET("/p", ok)
	fmt.Println("served", send(custom, "/c"), send(plain, "/p"))
	fmt.Println("ready")
	select {}
}
