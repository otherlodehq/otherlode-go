package listing

import (
	"fmt"
	"go/importer"
	"go/token"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/weave"
)

func differences(want, got *manifest.Package) []string {
	var out []string
	add := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if want.Path != got.Path || want.Name != got.Name {
		add("package %s %s against %s %s", want.Path, want.Name, got.Path, got.Name)
	}
	var classes []manifest.Class
	for _, c := range want.Classes {
		var probes []manifest.Probe
		for _, p := range c.Probes {
			if !p.Lambda {
				probes = append(probes, p)
			}
		}
		if len(probes) > 0 {
			c.Probes = probes
			classes = append(classes, c)
		}
	}
	if len(classes) != len(got.Classes) {
		add("%d classes against %d", len(classes), len(got.Classes))
		return out
	}
	for i, w := range classes {
		g := got.Classes[i]
		if w.Name != g.Name || w.SourceFile != g.SourceFile || w.Kind != g.Kind {
			add("class %s %s %d against %s %s %d", w.Name, w.SourceFile, w.Kind, g.Name, g.SourceFile, g.Kind)
			continue
		}
		if !coversPackages(g.Packages, w.Packages) {
			add("class %s packages %v do not cover %v", w.Name, g.Packages, w.Packages)
		}
		if len(w.Probes) != len(g.Probes) {
			add("class %s has %d probes against %d", w.Name, len(w.Probes), len(g.Probes))
			continue
		}
		for j, wp := range w.Probes {
			gp := g.Probes[j]
			if wp.Method != gp.Method || wp.Descriptor != gp.Descriptor || wp.Line != gp.Line || wp.Static != gp.Static || wp.Generated != gp.Generated || !slices.Equal(wp.ParamNames, gp.ParamNames) {
				add("probe %s.%s: %q %d static=%v gen=%v %q against %q %d static=%v gen=%v %q", w.Name, wp.Method, wp.Descriptor, wp.Line, wp.Static, wp.Generated, wp.ParamNames, gp.Descriptor, gp.Line, gp.Static, gp.Generated, gp.ParamNames)
			}
		}
	}
	if !slices.Equal(want.Skipped, got.Skipped) {
		add("skipped %v against %v", want.Skipped, got.Skipped)
	}
	return out
}

func coversPackages(got, want []manifest.GoPackage) bool {
	if len(got) == 0 || len(want) == 0 || got[0] != want[0] {
		return false
	}
	have := map[string]string{}
	for _, g := range got {
		have[g.Path] = g.Name
	}
	for _, w := range want {
		if name, ok := have[w.Path]; !ok || name != w.Name {
			return false
		}
	}
	return true
}

var fixtureNames = map[string]string{
	"context": "context", "iter": "iter", "fmt": "fmt", "io": "io", "strings": "strings", "sync": "sync",
	"time": "time", "net/http": "http", "math/rand/v2": "rand", "os": "os",
	"example.com/yaml.v3": "yaml", "unsafe": "unsafe", "sort": "sort", "bytes": "bytes", "runtime": "runtime",
}

func fixtureResolve(p string) (string, string, bool) {
	n, ok := fixtureNames[p]
	return p, n, ok
}

func renderFiles(path string, srcs map[string]string) (*manifest.Package, string) {
	var files []File
	for name, src := range srcs {
		files = append(files, File{Name: "/src/" + name, Src: []byte(src)})
	}
	return Render(path, files, fixtureResolve)
}

func agree(t *testing.T, path string, srcs map[string]string) *manifest.Package {
	t.Helper()
	got, why := renderFiles(path, srcs)
	if why != "" {
		t.Fatalf("unreadable: %s", why)
	}
	var in []weave.Input
	for _, name := range slices.Sorted(mapKeys(srcs)) {
		in = append(in, weave.Input{Name: "/src/" + name, Src: []byte(srcs[name])})
	}
	fset := token.NewFileSet()
	res, err := weave.Weave(in, weave.Options{Path: path, Fset: fset, Importer: importer.ForCompiler(fset, "gc", nil)})
	if err != nil {
		t.Fatal(err)
	}
	if d := differences(res.Manifest, got); len(d) > 0 {
		t.Fatalf("render departs from the weave:\n%s", strings.Join(d, "\n"))
	}
	return got
}

func mapKeys(m map[string]string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func probeOf(t *testing.T, p *manifest.Package, class, method string) manifest.Probe {
	t.Helper()
	for _, c := range p.Classes {
		if c.Name == class {
			for _, pr := range c.Probes {
				if pr.Method == method {
					return pr
				}
			}
		}
	}
	t.Fatalf("no probe %s %s", class, method)
	return manifest.Probe{}
}
