package otherlode

import (
	"fmt"
	"go/importer"
	"go/token"
	"io"
	"os"
	"strings"
	"testing"
	"unsafe"

	"go.otherlode.dev/go/internal/implcheck"
	"go.otherlode.dev/go/internal/manifest"
	"go.otherlode.dev/go/internal/weave"
)

type program struct {
	*implcheck.Program
	woven []*manifest.Package
	rules func(string) bool
}

// loadProgram type-checks every package of the patterns' dependency graph from
// source, in one universe, and weaves the packages that rules selects.
func loadProgram(t *testing.T, dir string, env []string, rules func(listed map[string]implcheck.Listed) func(string) bool, patterns ...string) *program {
	t.Helper()
	ip, rule, err := implcheck.Load(dir, env, true, rules, patterns...)
	if err != nil {
		t.Fatal(err)
	}
	p := &program{Program: ip, rules: rule}
	t.Logf("%d packages type-checked from source with %d errors", len(p.Listed), p.Errors)

	export := map[string]string{}
	std := map[string]bool{}
	for _, lp := range p.Listed {
		export[lp.ImportPath], std[lp.ImportPath] = lp.Export, lp.Standard
	}
	failed, cgo := 0, 0
	for _, lp := range p.Listed {
		if !p.rules(lp.ImportPath) || len(lp.GoFiles) == 0 {
			continue
		}
		if len(lp.CgoFiles) > 0 {
			cgo++
			continue
		}
		var in []weave.Input
		for _, f := range lp.GoFiles {
			src, err := os.ReadFile(lp.Dir + "/" + f)
			if err != nil {
				t.Fatal(err)
			}
			in = append(in, weave.Input{Name: lp.Dir + "/" + f, Src: src})
		}
		wfset := token.NewFileSet()
		lp := lp
		imp := importer.ForCompiler(wfset, "gc", func(path string) (io.ReadCloser, error) {
			if m, ok := lp.ImportMap[path]; ok {
				path = m
			}
			f, ok := export[path]
			if !ok || f == "" {
				return nil, fmt.Errorf("no export data for %q", path)
			}
			return os.Open(f)
		})
		res, err := weave.Weave(in, weave.Options{Path: lp.ImportPath, ScopedRanges: p.GoVersion >= "go1.27", GoVersion: p.GoVersion, Assembly: len(lp.SFiles) > 0, Fset: wfset, Importer: imp,
			InRules: p.rules, Std: func(s string) bool { return std[s] }})
		if err != nil {
			failed++
			t.Logf("weave %s: %v", lp.ImportPath, err)
			continue
		}
		p.woven = append(p.woven, res.Manifest)
	}
	t.Logf("%d packages woven, %d failed, %d cgo skipped", len(p.woven), failed, cgo)
	return p
}

func (p *program) table() *linkedTable {
	tbl := &linkedTable{format: tableFormat}
	for _, m := range p.woven {
		s := manifest.Encode(m)
		tbl.entries = append(tbl.entries, tableEntry{path: m.Path, counters: unsafe.Pointer(&make([]uint64, m.Counters+1)[0]), manifest: &s})
	}
	return tbl
}

func (p *program) newRun(warn func(string)) (*run, *fakeSink) {
	sink := &fakeSink{}
	return newRun(p.table(), resource{serviceName: "m", runID: "r"}, sink.send, func() int64 { return 1 }, warn, nil), sink
}

func stdRules(listed map[string]implcheck.Listed) func(string) bool {
	return func(path string) bool {
		lp, ok := listed[path]
		return ok && lp.Standard && !strings.HasPrefix(path, "internal/") && !strings.Contains(path, "/internal/") && path != "runtime" && !strings.HasPrefix(path, "runtime/") && path != "unsafe" && path != "C"
	}
}

func moduleRules(prefix string) func(map[string]implcheck.Listed) func(string) bool {
	return func(map[string]implcheck.Listed) func(string) bool {
		return func(path string) bool { return path == prefix || strings.HasPrefix(path, prefix+"/") }
	}
}
