package otherlode

import (
	"fmt"
	"go/types"
	"os"
	"slices"
	"sort"
	"testing"
)

type callerRef struct {
	class   *classState
	probe   int
	creates bool
	desc    string
}

type implementsReport struct {
	pairs, bodies, misses, fallbackUsed int
	extras                              int
	messages                            []string
}

func (rep *implementsReport) miss(format string, args ...any) {
	rep.misses++
	if len(rep.messages) < 40 {
		rep.messages = append(rep.messages, fmt.Sprintf(format, args...))
	}
}

func hasTypeParam(t types.Type, depth int) bool {
	if depth > 12 {
		return true
	}
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return true
	case *types.Named:
		for i := 0; i < t.TypeArgs().Len(); i++ {
			if hasTypeParam(t.TypeArgs().At(i), depth+1) {
				return true
			}
		}
	case *types.Pointer:
		return hasTypeParam(t.Elem(), depth+1)
	case *types.Slice:
		return hasTypeParam(t.Elem(), depth+1)
	case *types.Array:
		return hasTypeParam(t.Elem(), depth+1)
	case *types.Chan:
		return hasTypeParam(t.Elem(), depth+1)
	case *types.Map:
		return hasTypeParam(t.Key(), depth+1) || hasTypeParam(t.Elem(), depth+1)
	case *types.Signature:
		return t.TypeParams().Len() > 0 || t.RecvTypeParams().Len() > 0
	}
	return false
}

// checkImplements compares the interfaces the run sends with what
// types.Implements says over the type-checked program.
func checkImplements(t *testing.T, p *program, r *run) implementsReport {
	t.Helper()
	var rep implementsReport
	byName := map[string][]*classState{}
	for _, c := range r.classes {
		byName[c.name] = append(byName[c.name], c)
	}
	probeOf := func(class, method string) (*classState, int) {
		for _, c := range byName[class] {
			for i, pr := range c.probes {
				if pr.Method == method {
					return c, i
				}
			}
		}
		return nil, -1
	}
	callers := map[ifaceKey][]callerRef{}
	for _, c := range r.classes {
		for i, es := range c.edges {
			for _, e := range es {
				if e.virtual {
					k := ifaceKey{e.class, e.method}
					callers[k] = append(callers[k], callerRef{c, i, e.creates, e.descriptor})
				}
			}
		}
	}
	listed := map[[2]string]bool{}
	for _, c := range r.classes {
		for _, n := range c.interfaces {
			listed[[2]string{c.name, n}] = true
		}
	}
	justified := map[[2]string]bool{}

	type iface struct {
		name string
		t    *types.Interface
	}
	var ifaces []iface
	var concrete []types.Type
	for _, m := range p.woven {
		sp := p.source[m.Path]
		if sp == nil || sp.pkg == nil {
			continue
		}
		scope := sp.pkg.Scope()
		for _, name := range scope.Names() {
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			n, ok := tn.Type().(*types.Named)
			if !ok || n.TypeParams().Len() > 0 {
				continue
			}
			switch u := n.Underlying().(type) {
			case *types.Interface:
				if u.IsMethodSet() && u.NumMethods() > 0 {
					ifaces = append(ifaces, iface{m.Path + "." + name, u})
				}
			case *types.Pointer:
			default:
				concrete = append(concrete, n)
			}
		}
		for _, inst := range sp.info.Instances {
			n, ok := inst.Type.(*types.Named)
			if !ok || hasTypeParam(n, 0) || n.Origin().Obj().Pkg() == nil || !p.rules(n.Origin().Obj().Pkg().Path()) {
				continue
			}
			if _, isIface := n.Underlying().(*types.Interface); !isIface {
				concrete = append(concrete, n)
			}
		}
	}
	for _, T := range concrete {
		for _, I := range ifaces {
			if !types.Implements(T, I.t) && !types.Implements(types.NewPointer(T), I.t) {
				continue
			}
			rep.pairs++
			ms := types.NewMethodSet(types.NewPointer(T))
			for i := 0; i < I.t.NumMethods(); i++ {
				im := I.t.Method(i)
				sel := ms.Lookup(im.Pkg(), im.Name())
				if sel == nil {
					rep.miss("%s has no method %s for %s", T, im.Name(), I.name)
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
				decl := rn.Obj().Pkg().Path() + "." + rn.Obj().Name()
				cs, pi := probeOf(decl, f.Name())
				if cs == nil {
					continue
				}
				rep.bodies++
				justified[[2]string{decl, I.name}] = true
				if !listed[[2]string{decl, I.name}] {
					rep.miss("%s does not list %s, which %s implements through it (method %s)", decl, I.name, T, f.Name())
					continue
				}
				desc := cs.probes[pi].Descriptor
				for _, c := range callers[ifaceKey{I.name, im.Name()}] {
					if c.desc == desc {
						continue
					}
					rep.fallbackUsed++
					if !slices.ContainsFunc(c.class.edges[c.probe], func(w wireEdge) bool {
						return !w.virtual && w.class == decl && w.method == f.Name() && w.descriptor == desc && w.creates == c.creates
					}) {
						rep.miss("%s %s calls %s.%s as %q but %s has %q and no direct edge", c.class.name, c.class.probes[c.probe].Method, I.name, im.Name(), c.desc, decl, desc)
					}
				}
			}
		}
	}
	var extra [][2]string
	for k := range listed {
		if !justified[k] {
			rep.extras++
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
	return rep
}

func reportImplements(t *testing.T, name string, p *program) {
	t.Helper()
	var warned []string
	r, _ := p.newRun(func(s string) { warned = append(warned, s) })
	rep := checkImplements(t, p, r)
	listedTotal, fallback := 0, 0
	for _, c := range r.classes {
		listedTotal += len(c.interfaces)
	}
	fallback = r.edges.fallback
	t.Logf("%s: %d (type, interface) pairs, %d bodies checked, %d misses; %d listings, %d of them beyond what types.Implements justifies; %d fallback checks, %d fallback edges; stats %+v; warnings %q",
		name, rep.pairs, rep.bodies, rep.misses, listedTotal, rep.extras, rep.fallbackUsed, fallback, r.edges, warned)
	for _, m := range rep.messages {
		t.Errorf("miss: %s", m)
	}
	if rep.pairs < 50 || rep.bodies < 50 {
		t.Errorf("only %d pairs and %d bodies: the oracle found too little", rep.pairs, rep.bodies)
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
