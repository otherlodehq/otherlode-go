package routes

import "github.com/labstack/echo/v4"

func Hello(c echo.Context) error { return c.NoContent(200) }

func Other(c echo.Context) error { return c.NoContent(200) }

func Mw(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error { return next(c) }
}

func Register(e *echo.Echo, dir, favicon string) {
	e.GET("/", Hello)
	e.GET("/exact", Hello)
	e.GET("/sp/long", Hello)
	e.GET("/sp/lo", Other)
	e.GET("/user/:id", Hello)
	e.GET("/files/*", Hello)
	e.GET("/users/profile/edit", Hello)
	e.GET("/users/:id/settings", Other)
	v1 := e.Group("/api/v1", Mw)
	v1.GET("/items", Hello)
	v1.POST("/items/:id", Other)
	v1.Any("/gany", Hello)
	v1.Static("/gassets", dir)
	e.Any("/any", Hello)
	e.Match([]string{"GET", "POST"}, "/match", Other)
	e.File("/favicon.ico", favicon)
	e.Static("/assets", dir)
	e.GET("/u/:id", Hello)
	e.GET("/dup", Hello)
	e.GET("/s/*", Hello)
	e.GET("/tslash/", Hello)
	e.GET("/esc/\\:verb", Hello)
	e.GET("/act/:id\\:cancel", Hello)
	e.Add("PURGE", "/purge", Hello)
	e.RouteNotFound("/nf/*", Hello)
	e.GET("/shared", Hello)
	e.GET("/m405", Hello)
	e.RouteNotFound("/m405", Hello)
	e.Group("/grp", Mw)
	e.Host("api.example.com").GET("/hostshared", Hello)
}
