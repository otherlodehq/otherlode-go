package otherlode

import (
	"os"
	"slices"
	"sort"
	"testing"

	"go.otherlode.dev/go/internal/implcheck"
)

type observed struct {
	byName  map[string][]*classState
	callers map[ifaceKey][]implcheck.Caller
	listed  map[[2]string]bool
}

func observe(r *run) *observed {
	o := &observed{byName: map[string][]*classState{}, callers: map[ifaceKey][]implcheck.Caller{}, listed: map[[2]string]bool{}}
	for _, c := range r.classes {
		o.byName[c.name] = append(o.byName[c.name], c)
		for _, n := range c.interfaces {
			o.listed[[2]string{c.name, n}] = true
		}
	}
	for _, c := range r.classes {
		for i, es := range c.edges {
			for _, e := range es {
				if !e.virtual {
					continue
				}
				c, i, creates := c, i, e.creates
				k := ifaceKey{e.class, e.method}
				o.callers[k] = append(o.callers[k], implcheck.Caller{Class: c.name, Method: c.probes[i].Method, Creates: creates, Descriptor: e.descriptor,
					Direct: func(class, method, descriptor string) bool {
						return slices.ContainsFunc(c.edges[i], func(w wireEdge) bool {
							return !w.virtual && w.class == class && w.method == method && w.descriptor == descriptor && w.creates == creates
						})
					}})
			}
		}
	}
	return o
}

func (o *observed) Listed(class, iface string) bool { return o.listed[[2]string{class, iface}] }

func (o *observed) ProbeDescriptor(class, method string) (string, bool) {
	for _, c := range o.byName[class] {
		for _, pr := range c.probes {
			if pr.Method == method {
				return pr.Descriptor, true
			}
		}
	}
	return "", false
}

func (o *observed) Callers(iface, method string) []implcheck.Caller {
	return o.callers[ifaceKey{iface, method}]
}

func checkImplements(t *testing.T, p *program, r *run) (rep implcheck.Report, extras int) {
	t.Helper()
	var pkgs []implcheck.Package
	for _, m := range p.woven {
		sp := p.Source[m.Path]
		if sp == nil {
			continue
		}
		ip := implcheck.Package{Path: m.Path, Pkg: sp.Pkg}
		for _, inst := range sp.Info.Instances {
			ip.Instances = append(ip.Instances, inst)
		}
		pkgs = append(pkgs, ip)
	}
	concrete, ifaces := implcheck.Collect(pkgs, p.rules)
	obs := observe(r)
	rep = implcheck.Check(concrete, ifaces, p.rules, obs)
	var extra [][2]string
	for k := range obs.listed {
		if !rep.Justified[k] {
			extras++
			extra = append(extra, k)
		}
	}
	if os.Getenv("OTHERLODE_SHOW_EXTRAS") != "" {
		sort.Slice(extra, func(i, j int) bool { return extra[i][0]+extra[i][1] < extra[j][0]+extra[j][1] })
		for i, k := range extra {
			if i%25 == 0 {
				t.Logf("extra %s lists %s", k[0], k[1])
			}
		}
	}
	return rep, extras
}

func checkEdgesLand(t *testing.T, r *run) (bad, unlisted int) {
	t.Helper()
	obs := observe(r)
	anyListed := map[string]bool{}
	for k := range obs.listed {
		anyListed[k[1]] = true
	}
	for _, c := range r.classes {
		for i, es := range c.edges {
			for _, e := range es {
				if e.virtual {
					if !anyListed[e.class] {
						unlisted++
					}
					continue
				}
				if d, ok := obs.ProbeDescriptor(e.class, e.method); !ok || d != e.descriptor {
					bad++
					if bad <= 20 {
						t.Errorf("%s %s sends an edge to %s %s %s that names no such probe (%q)", c.name, c.probes[i].Method, e.class, e.method, e.descriptor, d)
					}
				}
			}
		}
	}
	return bad, unlisted
}

func reportImplements(t *testing.T, name string, p *program) {
	t.Helper()
	var warned []string
	r, _ := p.newRun(func(s string) { warned = append(warned, s) })
	rep, extras := checkImplements(t, p, r)
	listedTotal := 0
	for _, c := range r.classes {
		listedTotal += len(c.interfaces)
	}
	t.Logf("%s: %d (type, interface) pairs, %d bodies checked, %d misses; %d listings, %d of them beyond what types.Implements justifies; %d fallback checks, %d fallback edges; stats %+v; warnings %q",
		name, rep.Pairs, rep.Bodies, len(rep.Misses), listedTotal, extras, rep.Fallback, r.edges.fallback, r.edges, warned)
	for _, m := range rep.Misses {
		t.Errorf("miss: %s", m)
	}
	bad, unlisted := checkEdgesLand(t, r)
	t.Logf("%s: %d direct edges name no probe; %d interface edges name an interface no class lists", name, bad, unlisted)
	if rep.Pairs < 50 || rep.Bodies < 50 {
		t.Errorf("only %d pairs and %d bodies: the oracle found too little", rep.Pairs, rep.Bodies)
	}
}

func TestEveryInterfaceTheStandardLibraryImplementsIsListedOnTheBodyThatImplementsIt(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the standard library")
	}
	p := loadProgram(t, t.TempDir(), nil, stdRules, "std")
	buf := false
	for _, m := range p.woven {
		for _, ty := range m.Types {
			buf = buf || ty.Class == "bytes.Buffer"
		}
	}
	if !buf {
		t.Fatal("bytes.Buffer is not among the woven types")
	}
	reportImplements(t, "std", p)
}

func TestEveryInterfaceTheServerRepositoryImplementsIsListedOnTheBodyThatImplementsIt(t *testing.T) {
	dir := os.Getenv("OTHERLODE_SERVER_DIR")
	if dir == "" {
		t.Skip("OTHERLODE_SERVER_DIR is not set")
	}
	var env []string
	if mf := os.Getenv("OTHERLODE_SERVER_MODFILE"); mf != "" {
		env = append(env, "GOFLAGS=-mod=mod -modfile="+mf)
	}
	module := "github.com/otherlodehq/otherlode-server"
	p := loadProgram(t, dir, env, moduleRules(module), "./...")
	reportImplements(t, "server", p)
}
