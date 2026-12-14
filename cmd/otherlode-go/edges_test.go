package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

var genManifest = regexp.MustCompile(`(?m)^var otherlode_m = (".*")$`)

// workManifests builds the fixture and reads back the manifest of each
// package the tool wove.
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

// expected resolves every edge of every probe against the declared probes,
// the way the weave names them and not the way the runtime looks them up,
// and lists the misses by cause.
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

func TestEveryEdgeNamesAProbeTheLinkedManifestsDeclare(t *testing.T) {
	dir := fixture(t, "edges")
	pkgs := workManifests(t, dir, "example.com/edges")
	if len(pkgs) < 4 {
		t.Fatalf("only %d manifests: %v", len(pkgs), pkgs)
	}
	want, misses, outside, interfaces, unnamed := declare(pkgs).expected(pkgs)
	t.Logf("%d probes with edges; %d out of scope or bodyless, %d interface (no probe), %d unnamed, %d misses", len(want), len(outside), len(interfaces), len(unnamed), len(misses))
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
