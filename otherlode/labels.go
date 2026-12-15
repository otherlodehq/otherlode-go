package otherlode

import (
	"slices"
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

// The kinds are the wire's OutsideCallerKind numbers. The lowest number
// that applies to a body is its reason.
const (
	outOverridesMethod uint64 = 1
	outPackageVariable uint64 = 3
	outLinkname        uint64 = 4
	outAssembly        uint64 = 6
)

type outsideCaller struct {
	kind     uint64
	typeName string
}

type bodyKey struct{ class, method string }

func (x *calleeIndex) label(k bodyKey, c outsideCaller) {
	if cur, ok := x.labels[k]; ok && cur.kind <= c.kind {
		return
	}
	x.labels[k] = c
}

func (x *calleeIndex) assignLabels(byName map[string][]*typeRec) {
	overrides := map[bodyKey]string{}
	x.implementers(x.outIfaces, byName, func(iface string, _ ifaceMethod, b body) {
		k := bodyKey{b.class, b.method}
		if cur, ok := overrides[k]; !ok || iface < cur {
			overrides[k] = iface
		}
	})
	for k, iface := range overrides {
		x.label(k, outsideCaller{outOverridesMethod, iface})
	}
	pkgs := slices.Clone(x.pkgs)
	slices.SortFunc(pkgs, func(a, b *manifest.Package) int { return strings.Compare(a.Path, b.Path) })
	for _, p := range pkgs {
		for _, ref := range p.InitRefs {
			for _, b := range x.initTargets(ref) {
				x.label(bodyKey{b.class, b.method}, outsideCaller{outPackageVariable, ref.Var})
			}
		}
	}
	for _, p := range pkgs {
		for _, l := range p.Linknames {
			if class, ok := x.funcs[p.Path][l.Local]; ok {
				x.label(bodyKey{class, l.Local}, outsideCaller{kind: outLinkname})
			}
			if path, name, ok := splitLinkTarget(l.Target); ok {
				if path == "main" {
					if x.hasMain {
						x.linknameMisses++
					}
					continue
				}
				found := false
				for _, n := range []string{name, name + "[...]"} {
					if class, hit := x.funcs[path][n]; hit {
						x.label(bodyKey{class, n}, outsideCaller{kind: outLinkname})
						found = true
						break
					}
				}
				if !found && x.woven[path] && !x.bodyless["f\x00"+path+"\x00"+name] {
					x.linknameMisses++
				}
			}
		}
	}
	for _, p := range pkgs {
		if !p.Assembly {
			continue
		}
		for _, c := range p.Classes {
			for _, pr := range c.Probes {
				if !pr.Lambda {
					x.label(bodyKey{c.Name, pr.Method}, outsideCaller{outAssembly, p.Path})
				}
			}
		}
	}
}

// A linker symbol writes a dot in its path's last element as %2e.
func splitLinkTarget(target string) (path, name string, ok bool) {
	dot := strings.IndexByte(target[strings.LastIndexByte(target, '/')+1:], '.')
	if dot < 0 {
		return "", "", false
	}
	dot += strings.LastIndexByte(target, '/') + 1
	return strings.ReplaceAll(target[:dot], "%2e", "."), target[dot+1:], true
}

func (x *calleeIndex) initTargets(ref manifest.InitRef) []body {
	var st edgeStats
	var tagged []tagged
	for _, e := range ref.Edges {
		x.resolve(e, &st, &tagged)
	}
	x.unlabelled += st.unresolved
	var out []body
	for _, t := range tagged {
		if t.virtual {
			out = append(out, x.bodies[ifaceKey{t.class, t.method}]...)
			continue
		}
		out = append(out, body{t.class, t.method, t.descriptor})
	}
	for _, c := range ref.Converted {
		if c.Via != "" && !x.convertsViaPackage(c.Via) {
			continue
		}
		out = append(out, x.converted(c.Type)...)
	}
	return out
}

func (x *calleeIndex) outsideOf(c manifest.Class) []outsideCaller {
	var out []outsideCaller
	for i, pr := range c.Probes {
		if l, ok := x.labels[bodyKey{c.Name, pr.Method}]; ok {
			if out == nil {
				out = make([]outsideCaller, len(c.Probes))
			}
			out[i] = l
		}
	}
	return out
}
