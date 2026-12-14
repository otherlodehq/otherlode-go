package main

import (
	"path/filepath"
	"slices"
	"strings"
)

var frameworkMarkers = []struct {
	id       string
	packages []string
}{
	{"go-gin", []string{"github.com/gin-gonic/gin"}},
	{"go-chi", []string{"github.com/go-chi/chi", "github.com/go-chi/chi/v5"}},
	{"go-echo", []string{"github.com/labstack/echo", "github.com/labstack/echo/v4", "github.com/labstack/echo/v5"}},
	{"go-gorilla-mux", []string{"github.com/gorilla/mux"}},
	{"go-grpc", []string{"google.golang.org/grpc"}},
}

func markerTable(pkgs []listed) string {
	var b strings.Builder
	for _, m := range frameworkMarkers {
		var found []string
		for _, p := range pkgs {
			if slices.Contains(m.packages, p.path) {
				found = append(found, p.path)
			}
		}
		if len(found) > 0 {
			slices.Sort(found)
			b.WriteString(m.id + "\t" + strings.Join(found, ",") + "\n")
		}
	}
	return b.String()
}

func dirTable(pkgs []listed, trimpath bool) string {
	if trimpath {
		return ""
	}
	var b strings.Builder
	claimed := map[string]bool{}
	for _, external := range []bool{false, true} {
		for _, p := range pkgs {
			if p.std || p.dir == "" || p.xtest != external || !slices.Contains(p.imports, "net/http") {
				continue
			}
			dir := filepath.ToSlash(p.dir)
			if claimed[dir] {
				continue
			}
			claimed[dir] = true
			path := p.path
			if external {
				path = strings.TrimSuffix(path, "_test")
			}
			b.WriteString(dir + "\t" + path + "\n")
		}
	}
	return b.String()
}
