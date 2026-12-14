package main

import (
	"strings"
	"testing"
)

func TestMarkerTableNamesTheLinkedFrameworkPackages(t *testing.T) {
	pkgs := []listed{
		{path: "fmt", std: true},
		{path: "github.com/gin-gonic/gin"},
		{path: "github.com/gin-gonic/gin/binding"},
		{path: "github.com/go-chi/chi/v5"},
		{path: "github.com/go-chi/chi/v5/middleware"},
		{path: "github.com/labstack/echo/v4"},
		{path: "github.com/gorilla/mux"},
		{path: "google.golang.org/grpc/codes"},
		{path: "github.com/gorilla/websocket"},
	}
	want := "go-gin\tgithub.com/gin-gonic/gin\ngo-chi\tgithub.com/go-chi/chi/v5\ngo-echo\tgithub.com/labstack/echo/v4\ngo-gorilla-mux\tgithub.com/gorilla/mux\n"
	if got := markerTable(pkgs); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := markerTable([]listed{{path: "google.golang.org/grpc"}, {path: "github.com/go-chi/chi"}, {path: "github.com/go-chi/chi/v5"}}); got != "go-chi\tgithub.com/go-chi/chi,github.com/go-chi/chi/v5\ngo-grpc\tgoogle.golang.org/grpc\n" {
		t.Fatalf("got %q", got)
	}
	if got := markerTable([]listed{{path: "fmt", std: true}, {path: "example.com/app"}}); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestDirTableHoldsEachPackageThatImportsNetHTTP(t *testing.T) {
	pkgs := []listed{
		{path: "net/http", std: true, dir: "/goroot/src/net/http", imports: []string{"net/url"}},
		{path: "net/http/pprof", std: true, dir: "/goroot/src/net/http/pprof", imports: []string{"net/http"}},
		{path: "example.com/app", dir: "/src/app", imports: []string{"fmt", "net/http"}, modPath: "example.com/app", mainMod: true},
		{path: "example.com/app/quiet", dir: "/src/app/quiet", imports: []string{"fmt"}, modPath: "example.com/app", mainMod: true},
		{path: "github.com/x/y/sub", dir: "/mod/github.com/x/y@v1.2.3/sub", imports: []string{"net/http"}, modPath: "github.com/x/y", modVer: "v1.2.3"},
		{path: "example.com/nodir", imports: []string{"net/http"}},
	}
	got := strings.Split(strings.TrimSpace(dirTable(pkgs)), "\n")
	want := []string{
		"/src/app\texample.com/app",
		"example.com/app\texample.com/app",
		"/mod/github.com/x/y@v1.2.3/sub\tgithub.com/x/y/sub",
		"github.com/x/y@v1.2.3/sub\tgithub.com/x/y/sub",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}
