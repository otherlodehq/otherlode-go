package main

import (
	"path/filepath"
	"slices"
	"strings"
)

// frameworkMarkers lists the packages whose link the agent reports. The
// claim is that the binary links the package, not that it serves routes.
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

// markerTable returns one line per marker whose package the build links:
// the marker's id, a tab and the linked packages separated by commas.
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

// dirTable returns one line per linked package outside the standard
// library that imports net/http: a directory as the compiler records it in
// a file name, a tab and the import path. A directory has its plain form
// and its -trimpath form.
func dirTable(pkgs []listed) string {
	var b strings.Builder
	for _, p := range pkgs {
		if p.std || p.dir == "" || !slices.Contains(p.imports, "net/http") {
			continue
		}
		b.WriteString(filepath.ToSlash(p.dir) + "\t" + p.path + "\n")
		trimmed := p.path
		if p.modPath != "" && !p.mainMod && p.modVer != "" {
			trimmed = p.modPath + "@" + p.modVer + strings.TrimPrefix(p.path, p.modPath)
		}
		b.WriteString(trimmed + "\t" + p.path + "\n")
	}
	return b.String()
}
