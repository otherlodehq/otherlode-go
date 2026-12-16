package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
	"github.com/labstack/echo/v4"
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
	serve(g, "/g/1")
	serve(e, "/e/1")
	serve(e, "/e/2")
	fmt.Println("ready")
	select {}
}
