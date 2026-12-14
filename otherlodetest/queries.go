package otherlodetest

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Role says which side of a branch site an outcome counts.
type Role string

// The roles of a branch outcome.
const (
	RoleThen    Role = "then"
	RoleElse    Role = "else"
	RoleCase    Role = "case"
	RoleDefault Role = "default"
	RoleLoop    Role = "loop"
)

// Branch describes one counted outcome of a branch site. Line is the line of
// the if, switch, select or for keyword. Label is the case clause of a
// RoleCase outcome, built as the docs describe, and empty for the others.
type Branch struct {
	Line      int
	Role      Role
	Label     string
	Condition string
	Key       string
	Routine   string
}

// Endpoint describes a route the run declared. Verb is "*" for a pattern
// with no method, and Route is the template the agent reports.
type Endpoint struct {
	Verb          string
	Route         string
	Pattern       string
	HandlerClass  string
	HandlerMethod string
	Registrant    string
}

// SkippedClass is code inside the include rules that the agent left without
// a probe.
type SkippedClass struct {
	Class  string
	Reason string
}

// DisabledModule is an endpoint module that counts nothing.
type DisabledModule struct {
	Module string
	Reason string
}

func (k *Kit) lock() (*model, error) {
	if err := k.ready(); err != nil {
		return nil, err
	}
	k.m.mu.Lock()
	return k.m, nil
}

func (m *model) skipFor(class string) (string, bool) {
	for _, s := range m.skipped {
		if s.class == class {
			return s.reason, true
		}
		if rest, ok := strings.CutPrefix(class, s.class); ok && len(rest) > 1 && !strings.Contains(rest[1:], "/") &&
			(rest[0] == '.' || rest[0] == '/' && strings.HasSuffix(rest, ".go")) {
			return s.reason, true
		}
	}
	return "", false
}

func (m *model) methodNames(class string) []string {
	var names []string
	for _, p := range m.order {
		if p.class == class && p.kind == probeMethod && !slices.Contains(names, p.method) {
			names = append(names, p.method)
		}
	}
	sort.Strings(names)
	return names
}

func (m *model) methods(class, method string) ([]*probe, error) {
	var out []*probe
	known := false
	for _, p := range m.order {
		if p.class != class {
			continue
		}
		known = true
		if p.kind == probeMethod && p.method == method {
			out = append(out, p)
		}
	}
	subject := fmt.Sprintf("%s in %s", method, class)
	if len(out) == 0 {
		for _, s := range m.skipped {
			if s.class == class && strings.Contains(s.reason, "function "+method+" ") {
				return nil, &NotCountedError{Subject: subject, Kind: NotCountedSkipped, Reason: s.reason}
			}
		}
		if !known {
			if why, ok := m.skipFor(class); ok {
				return nil, &NotCountedError{Subject: class, Kind: NotCountedSkipped, Reason: why}
			}
			return nil, &UnknownProbeError{Class: class, Method: method, Reason: "the manifest names no class with that name; check the name format, the include rules and the spelling"}
		}
		return nil, &UnknownProbeError{Class: class, Method: method, Reason: "the class has no method probe with that name; it has " + nameList(m.methodNames(class), 12)}
	}
	for _, p := range out {
		if p.generated {
			return nil, &NotCountedError{Subject: subject, Kind: NotCountedGenerated, Reason: "the function is in a generated file"}
		}
	}
	return out, nil
}

// HitCount returns how many times the function was entered. A function with
// no hit yet counts 0 only when the run declared it and counts it.
func (k *Kit) HitCount(class, method string) (int64, error) {
	m, err := k.lock()
	if err != nil {
		return 0, err
	}
	defer m.mu.Unlock()
	ps, err := m.methods(class, method)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, p := range ps {
		n += m.hits[p.id]
	}
	return n, nil
}

// WasHit reports whether the function was entered at least once.
func (k *Kit) WasHit(class, method string) (bool, error) {
	n, err := k.HitCount(class, method)
	return n > 0, err
}

func (m *model) branches(class, method string) ([]*probe, error) {
	ms, err := m.methods(class, method)
	if err != nil {
		return nil, err
	}
	var out []*probe
	for _, b := range m.order {
		if b.kind == probeBranch && b.class == class && b.method == method && b.descriptor == ms[0].descriptor {
			out = append(out, b)
		}
	}
	return out, nil
}

func (m *model) branchOf(b *probe) Branch {
	o := m.outcomes[probeID{b.id.class, b.branchIndex}]
	return Branch{Line: b.line, Role: o.role, Label: o.label, Condition: o.condition, Key: b.branchKey, Routine: o.routine}
}

// Branches lists the counted outcomes of a function, in source order.
func (k *Kit) Branches(class, method string) ([]Branch, error) {
	m, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	bs, err := m.branches(class, method)
	if err != nil {
		return nil, err
	}
	out := make([]Branch, 0, len(bs))
	for _, b := range bs {
		out = append(out, m.branchOf(b))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out, nil
}

// BranchCount returns how many times one outcome of a function ran. The
// outcome is named by the line of its site, its role and its label. A
// routine outcome has no count.
func (k *Kit) BranchCount(class, method string, line int, role Role, label string) (int64, error) {
	m, err := k.lock()
	if err != nil {
		return 0, err
	}
	defer m.mu.Unlock()
	bs, err := m.branches(class, method)
	if err != nil {
		return 0, err
	}
	var hit []*probe
	var have []string
	for _, b := range bs {
		d := m.branchOf(b)
		have = append(have, fmt.Sprintf("line %d %s %q", d.Line, d.Role, d.Label))
		if d.Line == line && d.Role == role && d.Label == label {
			hit = append(hit, b)
		}
	}
	switch len(hit) {
	case 0:
		return 0, &UnknownProbeError{Class: class, Method: method, Reason: fmt.Sprintf("no declared outcome at line %d with role %q and label %q; it declares %s", line, role, label, nameList(have, 12))}
	case 1:
		if r := m.branchOf(hit[0]).Routine; r != "" {
			return 0, &NotCountedError{Subject: fmt.Sprintf("the %s outcome at line %d of %s in %s", role, line, method, class), Kind: NotCountedRoutine, Reason: "a routine outcome (" + r + ") is declared and not counted"}
		}
		if hit[0].generated {
			return 0, &NotCountedError{Subject: fmt.Sprintf("the %s outcome at line %d of %s in %s", role, line, method, class), Kind: NotCountedGenerated, Reason: "the function is in a generated file"}
		}
		return m.hits[hit[0].id], nil
	}
	return 0, &AmbiguousProbeError{Class: class, Method: method, Count: len(hit)}
}

func normalVerb(v string) string {
	if v == "" {
		return "*"
	}
	return strings.ToUpper(v)
}

func (m *model) endpoint(verb, route string) (*endpointInfo, error) {
	verb = normalVerb(verb)
	if len(m.disabled) > 0 {
		d := m.disabled[0]
		return nil, &NotCountedError{Subject: fmt.Sprintf("the endpoint %s %s", verb, route), Kind: NotCountedEndpointModuleOff, Reason: fmt.Sprintf("endpoint module %s is off: %s", d.Module, d.Reason)}
	}
	var routes []string
	for _, e := range m.endpoints {
		if e.verb == verb && e.route == route {
			return e, nil
		}
		routes = append(routes, e.verb+" "+e.route)
	}
	sort.Strings(routes)
	return nil, &UnknownEndpointError{Verb: verb, Route: route, Reason: "the manifest names no such route; it names " + nameList(routes, 12)}
}

// CallCount returns how many requests matched the route. The verb is
// "*" or "" for a pattern with no method.
func (k *Kit) CallCount(verb, route string) (int64, error) {
	m, err := k.lock()
	if err != nil {
		return 0, err
	}
	defer m.mu.Unlock()
	e, err := m.endpoint(verb, route)
	if err != nil {
		return 0, err
	}
	return m.epHits[e.id], nil
}

// WasCalled reports whether at least one request matched the route.
func (k *Kit) WasCalled(verb, route string) (bool, error) {
	n, err := k.CallCount(verb, route)
	return n > 0, err
}

// Endpoints lists the routes the run declared, sorted by route and verb.
func (k *Kit) Endpoints() ([]Endpoint, error) {
	m, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	out := make([]Endpoint, 0, len(m.endpoints))
	for _, e := range m.endpoints {
		out = append(out, Endpoint{Verb: e.verb, Route: e.route, Pattern: e.pattern, HandlerClass: e.handlerClass, HandlerMethod: e.handlerMethod, Registrant: e.registrant})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Route != out[j].Route {
			return out[i].Route < out[j].Route
		}
		return out[i].Verb < out[j].Verb
	})
	return out, nil
}

// DisabledEndpointModules lists the endpoint modules that count nothing.
func (k *Kit) DisabledEndpointModules() ([]DisabledModule, error) {
	m, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	return slices.Clone(m.disabled), nil
}

// SkippedClasses lists the code the agent left without a probe, with the
// reason, sorted by class.
func (k *Kit) SkippedClasses() ([]SkippedClass, error) {
	m, err := k.lock()
	if err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	out := make([]SkippedClass, 0, len(m.skipped))
	for _, s := range m.skipped {
		out = append(out, SkippedClass{Class: s.class, Reason: s.reason})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Class < out[j].Class })
	return out, nil
}
