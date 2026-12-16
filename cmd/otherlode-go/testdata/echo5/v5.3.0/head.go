package main

import (
	"github.com/labstack/echo/v5"

	"example.com/echoapp/routes"
)

func newer(e *echo.Echo) *echo.Echo {
	e.Router().Add(echo.Route{Method: "OPTIONS", Path: "/optnil"})
	h := echo.NewWithConfig(echo.Config{Router: echo.NewRouter(echo.RouterConfig{AutoHandleHEAD: true})})
	h.GET("/headed", routes.Hello)
	return h
}
