package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

var genManifest = regexp.MustCompile(`(?m)^var otherlode_m = (".*")$`)

func workManifests(t *testing.T, dir string, rules string) map[string]*manifest.Package {
	t.Helper()
	out := buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + rules}, "build", "-work", "-o", "app", ".")
	m := regexp.MustCompile(`WORK=(\S+)`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no WORK in %q", out)
	}
	t.Cleanup(func() { os.RemoveAll(m[1]) })
	files, _ := filepath.Glob(filepath.Join(m[1], "b*", "otherlode", "otherlode_gen.go"))
	pkgs := map[string]*manifest.Package{}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		lit := genManifest.FindSubmatch(src)
		if lit == nil {
			t.Fatalf("%s holds no manifest", f)
		}
		s, err := strconv.Unquote(string(lit[1]))
		if err != nil {
			t.Fatal(err)
		}
		p, err := manifest.Decode(s)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		pkgs[p.Path] = p
	}
	return pkgs
}

type declared struct {
	methods  map[string]map[string]manifest.Probe
	funcs    map[string]map[string]string
	bodyless map[string]bool
	woven    map[string]bool
}

func declare(pkgs map[string]*manifest.Package) declared {
	d := declared{map[string]map[string]manifest.Probe{}, map[string]map[string]string{}, map[string]bool{}, map[string]bool{}}
	for path, p := range pkgs {
		if p.Skip != "" {
			continue
		}
		d.woven[path] = true
		d.funcs[path] = map[string]string{}
		for _, c := range p.Classes {
			d.methods[c.Name] = map[string]manifest.Probe{}
			for _, pr := range c.Probes {
				d.methods[c.Name][pr.Method] = pr
				if c.Kind == manifest.KindFile && !pr.Lambda {
					d.funcs[path][pr.Method] = c.Name
				}
			}
		}
		for _, s := range p.Skipped {
			if name, ok := manifest.Bodyless(s.Reason); ok {
				d.bodyless[path+" "+name] = true
				d.bodyless[s.Class+" "+name] = true
			}
		}
	}
	return d
}

type wireKey struct{ class, method string }

func (d declared) expected(pkgs map[string]*manifest.Package) (want map[wireKey][]string, misses, outside, interfaces, unnamed []string) {
	want = map[wireKey][]string{}
	for _, p := range pkgs {
		for _, c := range p.Classes {
			for _, pr := range c.Probes {
				for _, e := range pr.Edges {
					at := fmt.Sprintf("%s %s -> %s %s %s", c.Name, pr.Method, e.Owner, e.Name, e.Descriptor)
					k := "CALL"
					if e.Kind == manifest.EdgeCreates {
						k = "CREATES"
					}
					switch e.Form {
					case manifest.FormUnnamed:
						unnamed = append(unnamed, at)
						continue
					case manifest.FormInterface:
						if !d.woven[ownerPkg(e.Owner)] {
							outside = append(outside, at)
							continue
						}
						interfaces = append(interfaces, at)
						key := wireKey{c.Name, pr.Method}
						want[key] = append(want[key], fmt.Sprintf("%s %s %s %s virtual", k, e.Owner, e.Name, e.Descriptor))
						continue
					}
					class, path := e.Owner, ownerPkg(e.Owner)
					if e.Form == manifest.FormFunction {
						path = e.Owner
						class = d.funcs[path][e.Name]
					}
					if !d.woven[path] {
						outside = append(outside, at)
						continue
					}
					probe, ok := d.methods[class][e.Name]
					switch {
					case !ok && (d.bodyless[path+" "+strings.TrimSuffix(e.Name, "[...]")] || d.bodyless[class+" "+e.Name]):
						outside = append(outside, at+" (no Go body)")
						continue
					case !ok:
						misses = append(misses, at+" (no such probe)")
						continue
					case e.Generic && len(probe.ParamNames) != e.Arity:
						misses = append(misses, at+" (generic arity)")
						continue
					case !e.Generic && probe.Descriptor != e.Descriptor:
						misses = append(misses, at+" (descriptor "+probe.Descriptor+")")
						continue
					}
					key := wireKey{c.Name, pr.Method}
					want[key] = append(want[key], fmt.Sprintf("%s %s %s %s", k, class, e.Name, probe.Descriptor))
				}
			}
		}
	}
	return
}

func ownerPkg(class string) string {
	if strings.HasSuffix(class, ".go") {
		return class[:strings.LastIndex(class, "/")]
	}
	return class[:strings.LastIndex(class, ".")]
}

type mainRef struct {
	caller, kind, owner, name, class string
}

func mainRefs() []mainRef {
	const m = "example.com/edges/"
	platform := "plat_other.go"
	if runtime.GOOS == "linux" {
		platform = "plat_linux.go"
	}
	return []mainRef{
		{"main", "CALL", m + "shape", "NewSquare", m + "shape/shape.go"},
		{"main", "CALL", m + "shape", "Describe", m + "shape/shape.go"},
		{"main", "CALL", m + "gen", "Parse", m + "gen/parse.go"},
		{"main", "CALL", m + "util", "Map[...]", m + "util/util.go"},
		{"main", "CREATES", m + "main.go", "main.func1", m + "main.go"},
		{"main", "CALL", m + "util", "Sum", m + "util/util.go"},
		{"main", "CALL", m + "util", "AsmAdd", m + "util/util.go"},
		{"main", "CALL", m + "util.Box", "Add", m + "util.Box"},
		{"main", "CALL", m + "util.Box", "Each", m + "util.Box"},
		{"main", "CALL", m + "shape.Compound", "Describe", m + "shape.Compound"},
		{"main", "CALL", m + "shape.Square", "Area", m + "shape.Square"},
		{"main", "CREATES", m + "shape.Square", "Area", m + "shape.Square"},
		{"main", "CALL", m + "shape", "Apply", m + "shape/shape.go"},
		{"main", "CALL", m + "shape", "Fanout", m + "shape/shape.go"},
		{"main", "CALL", "example.com/edges", "hardShapes", m + "main.go"},
		{"hardShapes", "CALL", m + "hard", "Count", m + "hard/hard.go"},
		{"hardShapes", "CALL", m + "hard", "Tags", m + "hard/hard.go"},
		{"hardShapes", "CALL", m + "hard", "Send", m + "hard/hard.go"},
		{"hardShapes", "CALL", m + "hard", "Recv", m + "hard/hard.go"},
		{"hardShapes", "CALL", m + "hard", "Addr", m + "hard/hard.go"},
		{"hardShapes", "CALL", m + "hard.Inner", "Deep", m + "hard.Inner"},
		{"hardShapes", "CREATES", m + "hard.Inner", "Deep", m + "hard.Inner"},
		{"hardShapes", "CREATES", m + "hard.Inner", "Val", m + "hard.Inner"},
		{"hardShapes", "CALL", m + "hard.Pair", "Set", m + "hard.Pair"},
		{"hardShapes", "CALL", m + "hard.Pair", "Swap", m + "hard.Pair"},
		{"hardShapes", "CREATES", m + "main.go", "hardShapes.func1", m + "main.go"},
		{"hardShapes", "CALL", m + "hard", "Lined", m + "hard/lined.go"},
		{"hardShapes", "CALL", m + "hard", "Platform", m + "hard/" + platform},
	}
}

func checkMainEdges(t *testing.T, p *manifest.Package) {
	t.Helper()
	have := map[string]bool{}
	for _, c := range p.Classes {
		for _, pr := range c.Probes {
			for _, e := range pr.Edges {
				k := "CALL"
				if e.Kind == manifest.EdgeCreates {
					k = "CREATES"
				}
				have[strings.Join([]string{pr.Method, k, e.Owner, e.Name}, " ")] = true
			}
		}
	}
	for _, r := range mainRefs() {
		if !have[strings.Join([]string{r.caller, r.kind, r.owner, r.name}, " ")] {
			t.Errorf("%s has no %s edge to %s %s", r.caller, r.kind, r.owner, r.name)
		}
	}
}

func checkSentMainEdges(t *testing.T, sent map[wireKey][]string) {
	t.Helper()
	for _, r := range mainRefs() {
		prefix := r.kind + " " + r.class + " " + r.name + " "
		if !slices.ContainsFunc(sent[wireKey{"example.com/edges/main.go", r.caller}], func(s string) bool { return strings.HasPrefix(s, prefix) }) {
			t.Errorf("%s sent no %q edge: %q", r.caller, prefix, sent[wireKey{"example.com/edges/main.go", r.caller}])
		}
	}
}

func TestEveryEdgeNamesAProbeTheLinkedManifestsDeclare(t *testing.T) {
	dir := fixture(t, "edges")
	pkgs := workManifests(t, dir, "example.com/edges")
	if len(pkgs) < 4 {
		t.Fatalf("only %d manifests: %v", len(pkgs), pkgs)
	}
	want, misses, outside, interfaces, unnamed := declare(pkgs).expected(pkgs)
	var wantOutside []string
	if runtime.GOARCH == "amd64" {
		wantOutside = []string{"example.com/edges/util/util.go AsmAdd -> example.com/edges/util addAsm func(int, int) int (no Go body)"}
	}
	if !slices.Equal(outside, wantOutside) {
		t.Errorf("outside:\n got %q\nwant %q", outside, wantOutside)
	}
	wantInterfaces := []string{"example.com/edges/shape/shape.go Describe -> example.com/edges/shape.Shape Area func() float64"}
	if !slices.Equal(interfaces, wantInterfaces) {
		t.Errorf("interfaces:\n got %q\nwant %q", interfaces, wantInterfaces)
	}
	if len(unnamed) != 0 {
		t.Errorf("unnamed: %q", unnamed)
	}
	checkMainEdges(t, pkgs["example.com/edges"])
	for _, m := range misses {
		t.Errorf("miss: %s", m)
	}

	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	sent := map[wireKey][]string{}
	for _, p := range got {
		if p.path != "/v1/otherlode/manifest" {
			continue
		}
		for _, l := range p.msg.Msgs(3) {
			if l.Uint(3) != 1 {
				continue
			}
			for _, e := range l.Msgs(14) {
				k := "CALL"
				if e.Uint(5) == 1 {
					k = "CREATES"
				}
				v := ""
				if e.Uint(4) == 1 {
					v = " virtual"
				}
				key := wireKey{l.Str(4), l.Str(5)}
				sent[key] = append(sent[key], fmt.Sprintf("%s %s %s %s%s", k, e.Str(1), e.Str(2), e.Str(3), v))
			}
		}
	}
	checkSentMainEdges(t, sent)
	for k, w := range want {
		slices.Sort(w)
		w = slices.Compact(w)
		s := sent[k]
		slices.Sort(s)
		if !slices.Equal(w, s) {
			t.Errorf("%v:\n sent %q\n want %q", k, s, w)
		}
	}
	for k := range sent {
		if _, ok := want[k]; !ok {
			t.Errorf("%v sends edges that the manifests do not give it: %q", k, sent[k])
		}
	}
}

func TestACrossPackageFunctionUnderALineDirectiveIsNamedByItsFile(t *testing.T) {
	dir := fixture(t, "edges")
	pkgs := workManifests(t, dir, "example.com/edges")
	want, _, _, _, _ := declare(pkgs).expected(pkgs)
	got := want[wireKey{"example.com/edges/main.go", "main"}]
	line := "CALL example.com/edges/gen/parse.go Parse func(string) int"
	if !slices.Contains(got, line) {
		t.Fatalf("main has no %q in %q", line, got)
	}
	for _, e := range got {
		if strings.Contains(e, "parse.y") {
			t.Errorf("edge %q names the line directive's file", e)
		}
	}
}
