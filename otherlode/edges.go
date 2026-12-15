package otherlode

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// fallback counts the direct edges that stand in for an interface edge
	// whose descriptor an implementer's probe does not share.
	fallback int
	// widened counts the direct edges an unnamed callee gives.
	widened int
	// converted counts the creation edges that converted types give.
	converted int
	// intoSkipped counts the edges that name a package or class the run
	// skipped, so no probe of it is declared. They are not sent.
	intoSkipped int
	// unlabelled counts the initialiser references that name no probe, so
	// no label reaches it.
	unlabelled int
	// linknameMisses counts the //go:linkname targets in a woven package, or
	// in main when main is woven, that name no probe.
	linknameMisses int
}

type edgeSource uint8

const (
	fromEdge edgeSource = iota
	fromFallback
	fromWidening
	fromConversion
)

type tagged struct {
	wireEdge
	src edgeSource
}

type calleeInfo struct {
	descriptor string
	arity      int
}

type body struct{ class, method, descriptor string }

type ifaceMethod struct{ name, sig, descriptor string }

type ifaceKey struct{ iface, method string }

type typeRec struct {
	class   string
	methods []manifest.Method
	reach   []string
}

type declaredMethod struct {
	body
	sig string
}

type calleeIndex struct {
	indexed  map[*manifest.Package]bool
	pkgs     []*manifest.Package
	woven    map[string]bool
	converts map[string]bool
	methods  map[string]map[string]calleeInfo
	funcs    map[string]map[string]string
	bodyless map[string]bool
	skipped  map[string]bool
	hasMain  bool

	dirty      bool
	ifaces     map[string][]ifaceMethod
	listed     map[string]map[string]bool
	bodies     map[ifaceKey][]body
	anyListed  map[string]bool
	declared   map[string][]declaredMethod
	typeByCls  map[string]*typeRec
	targets    map[string][]body
	outIfaces  map[string][]ifaceMethod
	labels     map[bodyKey]outsideCaller
	unlabelled int

	linknameMisses int
}

func newCalleeIndex() *calleeIndex {
	return &calleeIndex{indexed: map[*manifest.Package]bool{}, woven: map[string]bool{}, converts: map[string]bool{}, methods: map[string]map[string]calleeInfo{},
		funcs: map[string]map[string]string{}, bodyless: map[string]bool{}, skipped: map[string]bool{}}
}

func (x *calleeIndex) absent(path string, st *edgeStats) {
	if x.skipped[path] {
		st.intoSkipped++
		return
	}
	st.outside++
}

func (x *calleeIndex) add(p *manifest.Package) {
	if x.indexed[p] {
		return
	}
	x.indexed[p] = true
	if p.Skip != "" {
		return
	}
	x.dirty = true
	x.pkgs = append(x.pkgs, p)
	x.woven[p.Path] = true
	x.hasMain = x.hasMain || p.Name == "main"
	x.converts[p.Path] = p.ConvertsTypeParams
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

func (x *calleeIndex) link() {
	if !x.dirty {
		return
	}
	x.dirty = false
	x.ifaces = map[string][]ifaceMethod{}
	x.outIfaces = map[string][]ifaceMethod{}
	x.listed = map[string]map[string]bool{}
	x.bodies = map[ifaceKey][]body{}
	x.anyListed = map[string]bool{}
	x.declared = map[string][]declaredMethod{}
	x.typeByCls = map[string]*typeRec{}
	x.targets = map[string][]body{}
	x.labels = map[bodyKey]outsideCaller{}
	x.unlabelled, x.linknameMisses = 0, 0

	var types []*typeRec
	byName := map[string][]*typeRec{}
	for _, p := range x.pkgs {
		for i := range p.Types {
			t := &typeRec{class: p.Types[i].Class, methods: p.Types[i].Methods, reach: p.Types[i].Reach}
			types = append(types, t)
			if t.class != "" {
				x.typeByCls[t.class] = t
			}
			seen := map[string]bool{}
			for _, m := range t.methods {
				if !seen[m.Name] {
					seen[m.Name] = true
					byName[m.Name] = append(byName[m.Name], t)
				}
				if t.class != "" && m.Decl == t.class {
					if info, ok := x.methods[t.class][m.Name]; ok {
						x.declared[m.Name] = append(x.declared[m.Name], declaredMethod{body{t.class, m.Name, info.descriptor}, m.Sig})
					}
				}
			}
		}
		for _, in := range p.Interfaces {
			if len(in.Methods) == 0 {
				continue
			}
			into := x.outIfaces
			if x.woven[ownerPackage(in.Class)] {
				into = x.ifaces
			}
			if _, dup := into[in.Class]; dup {
				continue
			}
			ms := make([]ifaceMethod, len(in.Methods))
			for i, m := range in.Methods {
				ms[i] = ifaceMethod{m.Name, m.Sig, m.Descriptor}
			}
			into[in.Class] = ms
		}
	}
	listed := map[string]map[string]bool{}
	list := func(class, iface string) {
		s := listed[class]
		if s == nil {
			s = map[string]bool{}
			listed[class] = s
		}
		s[iface] = true
	}
	x.implementers(x.ifaces, byName, func(iface string, m ifaceMethod, b body) {
		list(b.class, iface)
		x.anyListed[iface] = true
		k := ifaceKey{iface, m.name}
		if !slices.Contains(x.bodies[k], b) {
			x.bodies[k] = append(x.bodies[k], b)
		}
	})
	x.listed = listed
	for _, bs := range x.bodies {
		slices.SortFunc(bs, func(a, b body) int {
			return strings.Compare(a.class+"\x00"+a.method, b.class+"\x00"+b.method)
		})
	}
	x.assignLabels(byName)
}

func (x *calleeIndex) implementers(ifaces map[string][]ifaceMethod, byName map[string][]*typeRec, hit func(iface string, m ifaceMethod, b body)) {
	dynamic := map[ifaceKey]bool{}
	for iface, ms := range ifaces {
		rarest := ms[0]
		for _, m := range ms[1:] {
			if len(byName[m.name]) < len(byName[rarest.name]) {
				rarest = m
			}
		}
		for _, t := range byName[rarest.name] {
			entries := make([]*manifest.Method, len(ms))
			ok := true
			for i, m := range ms {
				for j := range t.methods {
					if t.methods[j].Name == m.name && manifest.SigMatch(m.sig, t.methods[j].Sig) {
						entries[i] = &t.methods[j]
						break
					}
				}
				if entries[i] == nil {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			for i, m := range ms {
				switch e := entries[i]; e.Decl {
				case "":
				case manifest.DynamicDecl:
					if k := (ifaceKey{iface, m.name}); !dynamic[k] {
						dynamic[k] = true
						for _, d := range x.declared[m.name] {
							if manifest.SigMatch(m.sig, d.sig) {
								hit(iface, m, d.body)
							}
						}
					}
				default:
					if info, ok := x.methods[e.Decl][e.Name]; ok {
						hit(iface, m, body{e.Decl, e.Name, info.descriptor})
					}
				}
			}
		}
	}
}

func (x *calleeIndex) interfaceNames(class string) []string {
	s := x.listed[class]
	if len(s) == 0 {
		return nil
	}
	out := make([]string, 0, len(s))
	for n := range s {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func exported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// converted returns the bodies a value of the class reaches by reflection or
// an interface: every exported method of its type and of the types its
// fields and elements hold, transitively.
func (x *calleeIndex) converted(class string) []body {
	if out, ok := x.targets[class]; ok {
		return out
	}
	var out []body
	seen := map[string]bool{}
	have := map[body]bool{}
	queue := []string{class}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if seen[c] {
			continue
		}
		seen[c] = true
		t := x.typeByCls[c]
		if t == nil {
			continue
		}
		for _, m := range t.methods {
			if m.Decl == "" || m.Decl == manifest.DynamicDecl || !exported(m.Name) {
				continue
			}
			if info, ok := x.methods[m.Decl][m.Name]; ok {
				if b := (body{m.Decl, m.Name, info.descriptor}); !have[b] {
					have[b] = true
					out = append(out, b)
				}
			}
		}
		queue = append(queue, t.reach...)
	}
	x.targets[class] = out
	return out
}

func (x *calleeIndex) convertsViaPackage(path string) bool {
	if !x.woven[path] {
		return true
	}
	return x.converts[path]
}

func (x *calleeIndex) resolve(e manifest.Edge, st *edgeStats, out *[]tagged) {
	x.link()
	edge := wireEdge{creates: e.Kind == manifest.EdgeCreates, method: e.Name}
	widen := func(sig string) {
		for _, d := range x.declared[e.Name] {
			if manifest.SigMatch(sig, d.sig) {
				w := edge
				w.class, w.descriptor = d.class, d.descriptor
				*out = append(*out, tagged{w, fromWidening})
			}
		}
	}
	switch e.Form {
	case manifest.FormUnnamed:
		st.unnamed++
		widen(e.Sig)
		return
	case manifest.FormInterface:
		if !x.woven[ownerPackage(e.Owner)] {
			x.absent(ownerPackage(e.Owner), st)
			return
		}
		ms, ok := x.ifaces[e.Owner]
		if !ok {
			st.unresolved++
			return
		}
		if !x.anyListed[e.Owner] {
			st.unnamed++
			for _, m := range ms {
				if m.name == e.Name {
					widen(m.sig)
				}
			}
			return
		}
		w := edge
		w.class, w.descriptor, w.virtual = e.Owner, e.Descriptor, true
		*out = append(*out, tagged{w, fromEdge})
		for _, b := range x.bodies[ifaceKey{e.Owner, e.Name}] {
			if b.descriptor == e.Descriptor {
				continue
			}
			w := edge
			w.class, w.method, w.descriptor = b.class, b.method, b.descriptor
			*out = append(*out, tagged{w, fromFallback})
		}
		return
	case manifest.FormFunction:
		if !x.woven[e.Owner] {
			x.absent(e.Owner, st)
			return
		}
		class, ok := x.funcs[e.Owner][e.Name]
		if !ok {
			if x.bodyless["f\x00"+e.Owner+"\x00"+strings.TrimSuffix(e.Name, "[...]")] {
				st.outside++
			} else {
				st.unresolved++
			}
			return
		}
		edge.class = class
	default:
		if !x.woven[ownerPackage(e.Owner)] {
			x.absent(ownerPackage(e.Owner), st)
			return
		}
		edge.class = e.Owner
	}
	info, ok := x.methods[edge.class][e.Name]
	switch {
	case !ok:
		if x.bodyless["m\x00"+e.Owner+"\x00"+e.Name] {
			st.outside++
		} else {
			st.unresolved++
		}
	case info.descriptor == e.Descriptor, e.Generic && info.arity == e.Arity:
		edge.descriptor = info.descriptor
		*out = append(*out, tagged{edge, fromEdge})
	default:
		st.unresolved++
	}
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

func (r *run) skipPackage(path string) {
	if r.callees == nil {
		r.callees = newCalleeIndex()
	}
	r.callees.skipped[path] = true
}

func (r *run) dropEdgesToUndeclaredClasses() {
	declared := make(map[string]bool, len(r.classes))
	for _, c := range r.classes {
		declared[c.name] = true
	}
	for _, c := range r.classes {
		dropped := false
		for i, es := range c.edges {
			kept := es[:0]
			for _, e := range es {
				if !e.virtual && !declared[e.class] {
					r.edges.intoSkipped++
					r.edges.sent--
					dropped = true
					continue
				}
				kept = append(kept, e)
			}
			c.edges[i] = kept
		}
		if dropped {
			c.bytes, c.elements = weight(c)
		}
	}
}

func (r *run) resolveEdges(p manifest.Probe) []wireEdge {
	if len(p.Edges) == 0 && len(p.Converted) == 0 {
		return nil
	}
	r.callees.link()
	var all []tagged
	for _, e := range p.Edges {
		r.callees.resolve(e, &r.edges, &all)
	}
	for _, c := range p.Converted {
		if c.Via != "" && !r.callees.convertsViaPackage(c.Via) {
			continue
		}
		for _, b := range r.callees.converted(c.Type) {
			all = append(all, tagged{wireEdge{class: b.class, method: b.method, descriptor: b.descriptor, creates: true}, fromConversion})
		}
	}
	var out []wireEdge
	seen := map[wireEdge]bool{}
	for _, w := range all {
		if seen[w.wireEdge] {
			continue
		}
		seen[w.wireEdge] = true
		out = append(out, w.wireEdge)
		switch w.src {
		case fromFallback:
			r.edges.fallback++
		case fromWidening:
			r.edges.widened++
		case fromConversion:
			r.edges.converted++
		}
	}
	r.edges.sent += len(out)
	return out
}
