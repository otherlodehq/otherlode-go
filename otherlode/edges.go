package otherlode

import (
	"strings"

	"go.otherlode.dev/go/internal/manifest"
)

type wireEdge struct {
	class      string
	method     string
	descriptor string
	virtual    bool
	creates    bool
}

type edgeStats struct {
	sent       int
	outside    int
	unnamed    int
	unresolved int
	dropped    int
}

type calleeInfo struct {
	descriptor string
	arity      int
}

type calleeIndex struct {
	indexed  map[*manifest.Package]bool
	woven    map[string]bool
	methods  map[string]map[string]calleeInfo
	funcs    map[string]map[string]string
	bodyless map[string]bool
}

func newCalleeIndex() *calleeIndex {
	return &calleeIndex{indexed: map[*manifest.Package]bool{}, woven: map[string]bool{}, methods: map[string]map[string]calleeInfo{},
		funcs: map[string]map[string]string{}, bodyless: map[string]bool{}}
}

func (x *calleeIndex) add(p *manifest.Package) {
	if x.indexed[p] {
		return
	}
	x.indexed[p] = true
	if p.Skip != "" {
		return
	}
	x.woven[p.Path] = true
	for _, c := range p.Classes {
		m := x.methods[c.Name]
		if m == nil {
			m = make(map[string]calleeInfo, len(c.Probes))
			x.methods[c.Name] = m
		}
		for _, pr := range c.Probes {
			m[pr.Method] = calleeInfo{pr.Descriptor, len(pr.ParamNames)}
			if c.Kind == manifest.KindFile && !pr.Lambda {
				f := x.funcs[p.Path]
				if f == nil {
					f = map[string]string{}
					x.funcs[p.Path] = f
				}
				f[pr.Method] = c.Name
			}
		}
	}
	for _, s := range p.Skipped {
		if name, ok := manifest.Bodyless(s.Reason); ok {
			if strings.HasPrefix(s.Class, p.Path+"/") && strings.HasSuffix(s.Class, ".go") {
				x.bodyless["f\x00"+p.Path+"\x00"+name] = true
			} else {
				x.bodyless["m\x00"+s.Class+"\x00"+name] = true
			}
		}
	}
}

func (x *calleeIndex) resolve(e manifest.Edge, st *edgeStats) (wireEdge, bool) {
	out := wireEdge{creates: e.Kind == manifest.EdgeCreates, method: e.Name}
	switch e.Form {
	case manifest.FormUnnamed:
		st.unnamed++
		return out, false
	case manifest.FormInterface:
		if !x.woven[ownerPackage(e.Owner)] {
			st.outside++
			return out, false
		}
		out.class, out.descriptor, out.virtual = e.Owner, e.Descriptor, true
		st.sent++
		return out, true
	case manifest.FormFunction:
		if !x.woven[e.Owner] {
			st.outside++
			return out, false
		}
		class, ok := x.funcs[e.Owner][e.Name]
		if !ok {
			if x.bodyless["f\x00"+e.Owner+"\x00"+strings.TrimSuffix(e.Name, "[...]")] {
				st.outside++
			} else {
				st.unresolved++
			}
			return out, false
		}
		out.class = class
	default:
		if !x.woven[ownerPackage(e.Owner)] {
			st.outside++
			return out, false
		}
		out.class = e.Owner
	}
	info, ok := x.methods[out.class][e.Name]
	switch {
	case !ok:
		if x.bodyless["m\x00"+e.Owner+"\x00"+e.Name] {
			st.outside++
		} else {
			st.unresolved++
		}
		return out, false
	case info.descriptor == e.Descriptor, e.Generic && info.arity == e.Arity:
		out.descriptor = info.descriptor
		st.sent++
		return out, true
	}
	st.unresolved++
	return out, false
}

func ownerPackage(class string) string {
	if strings.HasSuffix(class, ".go") {
		return class[:strings.LastIndexByte(class, '/')]
	}
	if i := strings.LastIndexByte(class, '.'); i >= 0 {
		return class[:i]
	}
	return class
}

func (r *run) indexPackages(ps []*manifest.Package) {
	if r.callees == nil {
		r.callees = newCalleeIndex()
	}
	for _, p := range ps {
		if p != nil {
			r.callees.add(p)
		}
	}
}

func (r *run) resolveEdges(p manifest.Probe) []wireEdge {
	if len(p.Edges) == 0 {
		return nil
	}
	var out []wireEdge
	seen := map[wireEdge]bool{}
	for _, e := range p.Edges {
		if w, ok := r.callees.resolve(e, &r.edges); ok && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}
