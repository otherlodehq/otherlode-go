package otherlode

import (
	"go/types"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/implcheck"
)

type overrideReport struct {
	pairs, bodies int
	misses        []string
	labelled      int
	extras        []string
}

func checkOverrides(t *testing.T, p *program, r *run) overrideReport {
	t.Helper()
	woven := map[string]bool{}
	for _, m := range p.woven {
		woven[m.Path] = true
	}
	out := map[string]*types.Interface{}
	for _, m := range p.woven {
		for _, in := range m.Interfaces {
			path := ownerPackage(in.Class)
			if woven[path] || len(in.Methods) == 0 {
				continue
			}
			name := strings.TrimPrefix(in.Class, path+".")
			var obj types.Object
			if in.Class == name {
				obj = types.Universe.Lookup(name)
			} else if sp := p.Source[path]; sp != nil && sp.Pkg != nil {
				obj = sp.Pkg.Scope().Lookup(name)
			}
			if tn, ok := obj.(*types.TypeName); ok {
				if i, ok := tn.Type().Underlying().(*types.Interface); ok && i.IsMethodSet() {
					out[in.Class] = i
				}
			}
		}
	}
	var pkgs []implcheck.Package
	for _, m := range p.woven {
		if sp := p.Source[m.Path]; sp != nil {
			ip := implcheck.Package{Path: m.Path, Pkg: sp.Pkg}
			for _, inst := range sp.Info.Instances {
				ip.Instances = append(ip.Instances, inst)
			}
			pkgs = append(pkgs, ip)
		}
	}
	concrete, _ := implcheck.Collect(pkgs, p.rules)

	labels := map[bodyKey]outsideCaller{}
	for _, c := range r.classes {
		for i, pr := range c.probes {
			if i < len(c.outside) && c.outside[i].kind != 0 {
				labels[bodyKey{c.name, pr.Method}] = c.outside[i]
			}
		}
	}
	probes := map[bodyKey]bool{}
	for _, c := range r.classes {
		for _, pr := range c.probes {
			probes[bodyKey{c.name, pr.Method}] = true
		}
	}

	var rep overrideReport
	justified := map[bodyKey][]string{}
	for _, T := range concrete {
		for name, I := range out {
			if !types.Implements(T, I) && !types.Implements(types.NewPointer(T), I) {
				continue
			}
			rep.pairs++
			ms := types.NewMethodSet(types.NewPointer(T))
			for i := 0; i < I.NumMethods(); i++ {
				im := I.Method(i)
				sel := ms.Lookup(im.Pkg(), im.Name())
				if sel == nil {
					continue
				}
				f, _ := sel.Obj().(*types.Func)
				if f == nil {
					continue
				}
				recv := f.Origin().Type().(*types.Signature).Recv().Type()
				if pt, ok := recv.(*types.Pointer); ok {
					recv = pt.Elem()
				}
				rn, ok := types.Unalias(recv).(*types.Named)
				if !ok || rn.Obj().Pkg() == nil || !p.rules(rn.Obj().Pkg().Path()) {
					continue
				}
				if _, isIface := rn.Underlying().(*types.Interface); isIface {
					continue
				}
				k := bodyKey{rn.Obj().Pkg().Path() + "." + rn.Obj().Name(), f.Name()}
				if !probes[k] {
					continue
				}
				rep.bodies++
				if !slices.Contains(justified[k], name) {
					justified[k] = append(justified[k], name)
				}
				if l, ok := labels[k]; !ok || l.kind != outOverridesMethod {
					rep.misses = append(rep.misses, k.class+" "+k.method+" implements "+name+" and carries "+labelText(labels[k]))
				}
			}
		}
	}
	for k, l := range labels {
		if l.kind != outOverridesMethod {
			continue
		}
		rep.labelled++
		if !slices.Contains(justified[k], l.typeName) {
			rep.extras = append(rep.extras, k.class+" "+k.method+" is labelled "+l.typeName)
		}
	}
	slices.Sort(rep.extras)
	return rep
}

func labelText(l outsideCaller) string {
	if l.kind == 0 {
		return "no label"
	}
	return "kind " + strconv.FormatUint(l.kind, 10) + " " + l.typeName
}

func reportOverrides(t *testing.T, name string, p *program) {
	t.Helper()
	r, _ := p.newRun(func(string) {})
	rep := checkOverrides(t, p, r)
	t.Logf("%s: %d (type, out-of-scope interface) pairs, %d bodies checked, %d misses; %d OVERRIDES_METHOD labels, %d beyond what types.Implements justifies", name, rep.pairs, rep.bodies, len(rep.misses), rep.labelled, len(rep.extras))
	for i, e := range rep.extras {
		if i < 10 {
			t.Logf("extra: %s", e)
		}
	}
	for i, m := range rep.misses {
		if i < 40 {
			t.Errorf("miss: %s", m)
		}
	}
}

func TestEveryBodyTypesImplementsFindsForAnOutOfScopeInterfaceCarriesTheLabelInTheServerRepository(t *testing.T) {
	dir := os.Getenv("OTHERLODE_SERVER_DIR")
	if dir == "" {
		t.Skip("OTHERLODE_SERVER_DIR is not set")
	}
	var env []string
	if mf := os.Getenv("OTHERLODE_SERVER_MODFILE"); mf != "" {
		env = append(env, "GOFLAGS=-mod=mod -modfile="+mf)
	}
	p := loadProgram(t, dir, env, moduleRules("github.com/otherlodehq/otherlode-server"), "./...")
	reportOverrides(t, "server", p)
}

func TestEveryBodyTypesImplementsFindsForAnOutOfScopeInterfaceCarriesTheLabelInTheStandardLibrary(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks the standard library")
	}
	reportOverrides(t, "std", loadProgram(t, t.TempDir(), nil, stdRules, "std"))
}
