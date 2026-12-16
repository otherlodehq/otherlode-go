package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/labstack/echo/v4"
	echo5 "github.com/labstack/echo/v5"
	_ "go.otherlode.dev/go/otherlode"
)

func serve(h http.Handler, target string) {
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", target, nil))
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	g := gin.New()
	g.GET("/g/:id", func(*gin.Context) {})
	e := echo.New()
	e.GET("/e/:id", func(c echo.Context) error { return c.NoContent(200) })
	f := echo5.New()
	f.GET("/f/:id", func(c *echo5.Context) error { return c.NoContent(200) })
	c := chi.NewRouter()
	c.Get("/c/{id}", func(http.ResponseWriter, *http.Request) {})
	serve(g, "/g/1")
	serve(e, "/e/1")
	serve(e, "/e/2")
	serve(f, "/f/1")
	serve(f, "/f/2")
	serve(f, "/f/3")
	for range 4 {
		serve(c, "/c/1")
	}
	fmt.Println("ready")
	select {}
}
