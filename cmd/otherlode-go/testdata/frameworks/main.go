package main

import (
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/go-chi/chi/v5"
	"github.com/gorilla/mux"
	"github.com/labstack/echo/v4"
	_ "go.otherlode.dev/go/otherlode"
	"google.golang.org/grpc/codes"
)

func main() {
	fmt.Println(gin.Name, chi.Name, echo.Name, mux.Name, codes.OK)
	select {}
}
