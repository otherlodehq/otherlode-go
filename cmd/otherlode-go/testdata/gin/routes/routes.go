package routes

import "github.com/gin-gonic/gin"

func Hello(c *gin.Context) {}

func Other(c *gin.Context) {}

func Mw(c *gin.Context) { c.Next() }

func Register(r *gin.Engine, dir, favicon string) {
	r.GET("/exact", Hello)
	r.GET("/sp/long", Hello)
	r.GET("/sp/lo", Other)
	r.GET("/user/:id", Hello)
	r.GET("/files/*path", Hello)
	r.GET("/users/profile/edit", Hello)
	r.GET("/users/:id/settings", Other)
	v1 := r.Group("/api/v1", Mw)
	v1.GET("/items", Hello)
	v1.POST("/items/:id", Other)
	r.Any("/any", Hello)
	r.Match([]string{"GET", "POST"}, "/match", Other)
	r.StaticFile("/favicon.ico", favicon)
	r.Static("/assets", dir)
	r.GET("/tsr", Hello)
	r.GET("/shared", Hello)
}
