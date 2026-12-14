// Package implcheck is test support: it checks what the agent sends about
// interfaces against what go/types says implements what.
package implcheck

import (
	"fmt"
	"go/types"
)

// Caller is one function that calls or creates an interface method.
type Caller struct {
	Class, Method string
	Creates       bool
	// Descriptor is the one its edge through the interface carries.
	Descriptor string
	// Direct reports whether the caller has an edge, of its own kind, that
	// names the body without going through the interface.
	Direct func(class, method, descriptor string) bool
}

// Observed is what a run sends.
type Observed interface {
	// Listed reports whether the class sends the interface among its
	// interface names.
	Listed(class, iface string) bool
	// ProbeDescriptor returns the descriptor of the class's probe for the
	// method, and false when the class has none.
	ProbeDescriptor(class, method string) (string, bool)
	// Callers returns every function with a virtual edge to the interface
	// method.
	Callers(iface, method string) []Caller
}

// Report is the result of Check.
type Report struct {
	Pairs, Bodies, Fallback int
	Misses                  []string
	// Justified holds each (class, interface) pair that some implementer
	// needs listed.
	Justified map[[2]string]bool
}

// Check asks, for every concrete type and interface that types.Implements
// accepts, whether the body that implements each method lists the interface,
// and whether every caller reaches the body, either by an equal descriptor
// or by a direct edge. A type is in scope when its package satisfies inScope.
func Check(concrete []types.Type, ifaces map[string]*types.Interface, inScope func(path string) bool, obs Observed) Report {
	rep := Report{Justified: map[[2]string]bool{}}
	miss := func(format string, args ...any) {
		if len(rep.Misses) < 40 {
			rep.Misses = append(rep.Misses, fmt.Sprintf(format, args...))
		}
	}
	for _, T := range concrete {
		for name, I := range ifaces {
			if !types.Implements(T, I) && !types.Implements(types.NewPointer(T), I) {
				continue
			}
			rep.Pairs++
			ms := types.NewMethodSet(types.NewPointer(T))
			for i := 0; i < I.NumMethods(); i++ {
				im := I.Method(i)
				sel := ms.Lookup(im.Pkg(), im.Name())
				if sel == nil {
					miss("%s has no method %s for %s", T, im.Name(), name)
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
				if !ok || rn.Obj().Pkg() == nil || !inScope(rn.Obj().Pkg().Path()) {
					continue
				}
				if _, isIface := rn.Underlying().(*types.Interface); isIface {
					continue
				}
				decl := rn.Obj().Pkg().Path() + "." + rn.Obj().Name()
				desc, ok := obs.ProbeDescriptor(decl, f.Name())
				if !ok {
					continue
				}
				rep.Bodies++
				rep.Justified[[2]string{decl, name}] = true
				if !obs.Listed(decl, name) {
					miss("%s does not list %s, which %s implements through it (method %s)", decl, name, T, f.Name())
					continue
				}
				for _, c := range obs.Callers(name, im.Name()) {
					if c.Descriptor == desc {
						continue
					}
					rep.Fallback++
					if !c.Direct(decl, f.Name(), desc) {
						miss("%s %s calls %s.%s as %q but %s has %q and no direct edge", c.Class, c.Method, name, im.Name(), c.Descriptor, decl, desc)
					}
				}
			}
		}
	}
	return rep
}

// HasTypeParam reports whether a type names a type parameter.
func HasTypeParam(t types.Type) bool { return hasTypeParam(t, 0) }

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

// Universe collects, from type-checked packages, the interfaces and the
// concrete types to compare. Each package gives its scope and the instances
// its code writes.
type Package struct {
	Path      string
	Pkg       *types.Package
	Instances []types.Instance
}

// Collect returns the named interfaces with at least one method and the
// concrete types, including instances of generic types, that the packages
// declare. A generic type counts through the instances inScope accepts.
func Collect(pkgs []Package, inScope func(path string) bool) (concrete []types.Type, ifaces map[string]*types.Interface) {
	ifaces = map[string]*types.Interface{}
	for _, p := range pkgs {
		if p.Pkg == nil {
			continue
		}
		scope := p.Pkg.Scope()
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
					ifaces[p.Path+"."+name] = u
				}
			case *types.Pointer:
			default:
				concrete = append(concrete, n)
			}
		}
		for _, inst := range p.Instances {
			n, ok := inst.Type.(*types.Named)
			if !ok || hasTypeParam(n, 0) || n.Origin().Obj().Pkg() == nil || !inScope(n.Origin().Obj().Pkg().Path()) {
				continue
			}
			if _, isIface := n.Underlying().(*types.Interface); !isIface {
				concrete = append(concrete, n)
			}
		}
	}
	return concrete, ifaces
}
