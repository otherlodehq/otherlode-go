// Package manifest encodes what the build tool learned about one woven
// package, in the form the runtime reads back.
package manifest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Version is the format version that Encode writes and Decode accepts.
const Version = 9

// Package is one compiled package inside the include rules.
type Package struct {
	Path string
	// Name is the name in the package clause.
	Name string
	// Skip is non-empty when the package was not woven, and says why.
	Skip string
	// Counters is the length of the package's counter array.
	Counters int
	Classes  []Class
	Skipped  []Skipped
	// FileReferences holds the references of source files that have no
	// file class.
	FileReferences []ClassReferences
	// ConvertsTypeParams is set when a function of the package makes a
	// value whose type names a type parameter reachable through an
	// interface, or passes a type parameter as a type argument.
	ConvertsTypeParams bool
	// Types lists the method sets of the concrete types the package
	// declares, and of the local and unnamed struct types its code writes.
	Types []Type
	// Interfaces lists the method sets of the named interfaces the package
	// declares or its code names.
	Interfaces []Interface
	// Assembly is set when the package's compile took assembly files.
	Assembly bool
	// Linknames lists the package's //go:linkname directives that name a
	// function.
	Linknames []Linkname
	// InitRefs lists, in initialisation order, what the initialisers of the
	// package's variables refer to.
	InitRefs []InitRef
}

// Linkname is one //go:linkname directive. Local is the probe name of the
// package-level function with a body that it names, and empty otherwise.
// Target is the directive's second operand, and empty when it has none.
type Linkname struct {
	Local  string
	Target string
}

// InitRef is what the initialiser of one package-level variable refers to.
// Var is the variable's import path, a dot and its name, and empty for the
// blank identifier. Edges holds the functions and methods the initialiser
// names, and Converted the types it converts to an interface.
type InitRef struct {
	Var       string
	Edges     []Edge
	Converted []Converted
}

// DynamicDecl is the Decl of a method that a type has through an embedded
// interface, so that whatever the field holds supplies its body.
const DynamicDecl = "*"

// Type is the method set of *T for one concrete type.
type Type struct {
	// Class is the class of a package-level type. A local or unnamed type
	// has none.
	Class   string
	Methods []Method
	// Reach lists the classes of the named types in the include rules that
	// a value of the type holds in its fields and elements, without those
	// types' own fields.
	Reach []string
}

// Method is one entry of a method set.
type Method struct {
	Name string
	// Sig is the canonical form of the signature that interface satisfaction
	// compares.
	Sig string
	// Decl is the class of the type that declares the body. It is empty when
	// no body is inside the include rules, and DynamicDecl when the method
	// comes from an embedded interface.
	Decl string
}

// Interface is the method set of a named interface, embedded interfaces
// flattened.
type Interface struct {
	Class   string
	Methods []InterfaceMethod
}

// InterfaceMethod is one method of an interface. Descriptor is the string a
// call edge through the interface carries.
type InterfaceMethod struct {
	Name       string
	Sig        string
	Descriptor string
}

// Converted is a type that a function turns into an interface value or
// passes as a type argument. Type is the class of a named type inside the
// include rules. Via is the import path of the generic that took it as a
// type argument when that generic is inside the include rules, and empty
// for a conversion or a generic outside them.
type Converted struct {
	Type string
	Via  string
}

// ClassReferences is the import paths that the package-level code of one
// file names.
type ClassReferences struct {
	Class      string
	References []string
}

// Kind says whether a Go class is a receiver type or a source file.
type Kind uint8

const (
	KindType Kind = 1
	KindFile Kind = 2
)

// Class is one Go class: a receiver type or a source file.
type Class struct {
	Name       string
	SourceFile string
	Kind       Kind
	// Packages lists the class's own package and each package its probes'
	// descriptors name.
	Packages []GoPackage
	// References lists the import paths that the file's package-level
	// declarations name. Only a file class has them.
	References []string
	Probes     []Probe
}

// GoPackage is an import path and the name in that package's clause.
type GoPackage struct {
	Path string
	Name string
}

// Probe is one function entry. Counter indexes the package's counter array.
// Generated is set when the function is declared in a generated file.
type Probe struct {
	Counter    int
	Method     string
	Descriptor string
	Line       int
	Lambda     bool
	Static     bool
	Generated  bool
	ParamNames []string
	// References lists, sorted, the import paths outside the include rules
	// and the standard library that the function's signature and body name.
	References []string
	// Edges lists the functions, methods and closures the function's body
	// refers to, in source order, once for each callee and kind. A callee in
	// a package outside the include rules, other than the package itself, is
	// absent, and so is a reference in code the weave drops.
	Edges []Edge
	// Converted lists, in source order, the types the function converts to an
	// interface or passes as a type argument, other than in dropped code.
	Converted []Converted
	Sites     []Site
}

// EdgeKind says how a function refers to another.
type EdgeKind uint8

const (
	// EdgeCall is a call, including one made with go or defer.
	EdgeCall EdgeKind = 1
	// EdgeCreates is a reference that creates a function value, such as a
	// function name, a method value or a method expression that is not
	// called, and every closure literal.
	EdgeCreates EdgeKind = 2
)

// Form says how an Edge names its callee.
type Form uint8

const (
	// FormMethod names a method of a concrete type. Owner is the type's class.
	FormMethod Form = 1
	// FormFunction names a function that has no receiver. Owner is the import
	// path of its package, and the runtime finds the file class.
	FormFunction Form = 2
	// FormInterface names a method of a named interface. Owner is the
	// interface's class, and the call is virtual.
	FormInterface Form = 3
	// FormUnnamed names a method of an interface that has no name, such as a
	// constraint written in place. Owner is the type as written, and the
	// call is virtual.
	FormUnnamed Form = 4
)

// Edge is one reference from a function to another.
type Edge struct {
	Kind EdgeKind
	Form Form
	// Generic is set when the callee's descriptor has type parameters or the
	// callee is a method of a generic type, so it cannot be compared with
	// the callee's own descriptor as a string.
	Generic bool
	// Arity is the number of parameters of the callee.
	Arity      int
	Owner      string
	Name       string
	Descriptor string
	// Sig is the canonical signature of an unnamed form's callee, and
	// empty for any other form.
	Sig string
}

// Role says which side of a branch site an outcome counts.
type Role uint8

const (
	// RoleFallThrough is the then side of an if.
	RoleFallThrough Role = 1
	// RoleTaken is the else side of an if.
	RoleTaken Role = 2
	// RoleCase is one clause of a switch, type switch or select.
	RoleCase Role = 3
	// RoleDefault is a default clause, written or added.
	RoleDefault Role = 4
	// RoleLoopBody is the body of a loop, counted on every iteration.
	RoleLoopBody Role = 5
)

// Routine says why an outcome is expected and never worth reporting alone.
type Routine uint8

const (
	// RoutineNone marks an ordinary outcome.
	RoutineNone Routine = 0
	// RoutineErrorReturn marks a then side that only returns an error it was given.
	RoutineErrorReturn Routine = 1
	// RoutineThrowOnly marks a then side that only panics with an error it was given.
	RoutineThrowOnly Routine = 2
)

// PartKind says how a Part reads.
type PartKind uint8

const (
	// PartCode is source text.
	PartCode PartKind = 1
	// PartStringLiteral is the unquoted value of a string literal.
	PartStringLiteral PartKind = 2
	// PartPlaceholder stands for a function literal and has no text.
	PartPlaceholder PartKind = 3
)

// Part is one piece of a condition or a label.
type Part struct {
	Kind PartKind
	Text string
}

// LineRange is the lines First to Last of the named source file.
type LineRange struct {
	File        string
	First, Last int
}

// Site is one branch site: an if, a switch, a select or a loop. Index
// counts the sites of a class. Guard is the Branch of the outcome that
// encloses the site, or -1.
type Site struct {
	Index     int
	Line      int
	Key       string
	Guard     int
	Condition []Part
	Outcomes  []Outcome
}

// Outcome is one counted side of a site. Counter indexes the package's
// counter array and Branch counts the outcomes of a class. Guarded lists
// lines that lie wholly inside the outcome and Partly lists lines it
// shares with other code.
type Outcome struct {
	Counter int
	Branch  int
	Role    Role
	Key     string
	Label   []Part
	Routine Routine
	Guarded []LineRange
	Partly  []LineRange
}

// Skipped is code inside the include rules that has no probe.
type Skipped struct {
	Class  string
	Reason string
}

// Encode returns p in the format Decode reads.
func Encode(p *Package) string {
	var w writer
	w.uint(Version)
	w.str(p.Path)
	w.str(p.Name)
	w.str(p.Skip)
	w.uint(uint64(p.Counters))
	table, index := stringTable(p)
	w.strs(table)
	w.uint(uint64(len(p.Classes)))
	for _, c := range p.Classes {
		w.str(c.Name)
		w.str(c.SourceFile)
		w.uint(uint64(c.Kind))
		w.uint(uint64(len(c.Packages)))
		for _, g := range c.Packages {
			w.str(g.Path)
			w.str(g.Name)
		}
		w.strs(c.References)
		w.uint(uint64(len(c.Probes)))
		for _, pr := range c.Probes {
			w.uint(uint64(pr.Counter))
			w.str(pr.Method)
			w.str(pr.Descriptor)
			w.uint(uint64(pr.Line))
			w.bool(pr.Lambda)
			w.bool(pr.Static)
			w.bool(pr.Generated)
			w.uint(uint64(len(pr.ParamNames)))
			for _, n := range pr.ParamNames {
				w.str(n)
			}
			w.strs(pr.References)
			w.edges(pr.Edges, index)
			w.converted(pr.Converted, index)
			w.uint(uint64(len(pr.Sites)))
			for _, st := range pr.Sites {
				w.site(st)
			}
		}
	}
	w.uint(uint64(len(p.Skipped)))
	for _, s := range p.Skipped {
		w.str(s.Class)
		w.str(s.Reason)
	}
	w.uint(uint64(len(p.FileReferences)))
	for _, f := range p.FileReferences {
		w.str(f.Class)
		w.strs(f.References)
	}
	w.bool(p.ConvertsTypeParams)
	w.uint(uint64(len(p.Types)))
	for _, t := range p.Types {
		w.uint(uint64(index[t.Class]))
		w.uint(uint64(len(t.Methods)))
		for _, m := range t.Methods {
			w.uint(uint64(index[m.Name]))
			w.uint(uint64(index[m.Sig]))
			w.uint(uint64(index[m.Decl]))
		}
		w.uint(uint64(len(t.Reach)))
		for _, c := range t.Reach {
			w.uint(uint64(index[c]))
		}
	}
	w.uint(uint64(len(p.Interfaces)))
	for _, i := range p.Interfaces {
		w.uint(uint64(index[i.Class]))
		w.uint(uint64(len(i.Methods)))
		for _, m := range i.Methods {
			w.uint(uint64(index[m.Name]))
			w.uint(uint64(index[m.Sig]))
			w.uint(uint64(index[m.Descriptor]))
		}
	}
	w.bool(p.Assembly)
	w.uint(uint64(len(p.Linknames)))
	for _, l := range p.Linknames {
		w.str(l.Local)
		w.str(l.Target)
	}
	w.uint(uint64(len(p.InitRefs)))
	for _, ref := range p.InitRefs {
		w.uint(uint64(index[ref.Var]))
		w.edges(ref.Edges, index)
		w.converted(ref.Converted, index)
	}
	return string(w.b)
}

func (w *writer) edges(es []Edge, index map[string]int) {
	w.uint(uint64(len(es)))
	for _, e := range es {
		w.uint(uint64(e.Kind))
		w.uint(uint64(e.Form))
		w.bool(e.Generic)
		w.uint(uint64(e.Arity))
		w.uint(uint64(index[e.Owner]))
		w.uint(uint64(index[e.Name]))
		w.uint(uint64(index[e.Descriptor]))
		if e.Form == FormUnnamed {
			w.uint(uint64(index[e.Sig]))
		}
	}
}

func (w *writer) converted(cs []Converted, index map[string]int) {
	w.uint(uint64(len(cs)))
	for _, c := range cs {
		w.uint(uint64(index[c.Type]))
		w.uint(uint64(index[c.Via]))
	}
}

func stringTable(p *Package) ([]string, map[string]int) {
	index := map[string]int{}
	var table []string
	add := func(s string) {
		if _, ok := index[s]; !ok {
			index[s] = len(table)
			table = append(table, s)
		}
	}
	addEdges := func(es []Edge, cs []Converted) {
		for _, e := range es {
			add(e.Owner)
			add(e.Name)
			add(e.Descriptor)
			if e.Form == FormUnnamed {
				add(e.Sig)
			}
		}
		for _, c := range cs {
			add(c.Type)
			add(c.Via)
		}
	}
	for _, c := range p.Classes {
		for _, pr := range c.Probes {
			addEdges(pr.Edges, pr.Converted)
		}
	}
	for _, ref := range p.InitRefs {
		add(ref.Var)
		addEdges(ref.Edges, ref.Converted)
	}
	for _, t := range p.Types {
		add(t.Class)
		for _, m := range t.Methods {
			add(m.Name)
			add(m.Sig)
			add(m.Decl)
		}
		for _, c := range t.Reach {
			add(c)
		}
	}
	for _, i := range p.Interfaces {
		add(i.Class)
		for _, m := range i.Methods {
			add(m.Name)
			add(m.Sig)
			add(m.Descriptor)
		}
	}
	return table, index
}

// Decode reads a package that Encode wrote from a valid Package. It returns
// an error when the string is damaged or holds a value out of range.
func Decode(s string) (*Package, error) {
	r := reader{s: s}
	if v := r.uint(); r.err == nil && v != Version {
		return nil, fmt.Errorf("manifest format %d, want %d", v, Version)
	}
	p := &Package{Path: r.str(), Name: r.str(), Skip: r.str(), Counters: r.int()}
	table := r.strs()
	for n := r.count(); n > 0; n-- {
		c := Class{Name: r.str(), SourceFile: r.str(), Kind: r.kind()}
		for k := r.count(); k > 0; k-- {
			c.Packages = append(c.Packages, GoPackage{Path: r.str(), Name: r.str()})
		}
		c.References = r.strs()
		type home struct{ probe, site int }
		branches := map[int]home{}
		type guard struct {
			branch int
			home
		}
		var guards []guard
		for m := r.count(); m > 0; m-- {
			pr := Probe{Counter: r.int(), Method: r.str(), Descriptor: r.str(), Line: r.int(), Lambda: r.bool(), Static: r.bool(), Generated: r.bool()}
			for k := r.count(); k > 0; k-- {
				pr.ParamNames = append(pr.ParamNames, r.str())
			}
			pr.References = r.strs()
			pr.Edges, pr.Converted = r.edges(table), r.converted(table)
			if r.err == nil && pr.Counter >= p.Counters {
				return nil, fmt.Errorf("probe %s counter %d of %d", pr.Method, pr.Counter, p.Counters)
			}
			for k := r.count(); k > 0; k-- {
				st := r.site()
				for _, o := range st.Outcomes {
					if r.err == nil && o.Counter >= p.Counters {
						return nil, fmt.Errorf("probe %s outcome counter %d of %d", pr.Method, o.Counter, p.Counters)
					}
					if _, dup := branches[o.Branch]; r.err == nil && dup {
						return nil, fmt.Errorf("class %s repeats branch %d", c.Name, o.Branch)
					}
					branches[o.Branch] = home{len(c.Probes), len(pr.Sites)}
				}
				if st.Guard >= 0 {
					guards = append(guards, guard{st.Guard, home{len(c.Probes), len(pr.Sites)}})
				}
				pr.Sites = append(pr.Sites, st)
			}
			c.Probes = append(c.Probes, pr)
		}
		for _, g := range guards {
			h, ok := branches[g.branch]
			if r.err == nil && !ok {
				return nil, fmt.Errorf("class %s has a guard on branch %d, which it does not have", c.Name, g.branch)
			}
			if r.err == nil && (h.probe != g.probe || h.site == g.site) {
				return nil, fmt.Errorf("class %s has a guard on branch %d, which is not in an enclosing site of the same method", c.Name, g.branch)
			}
		}
		p.Classes = append(p.Classes, c)
	}
	for n := r.count(); n > 0; n-- {
		p.Skipped = append(p.Skipped, Skipped{Class: r.str(), Reason: r.str()})
	}
	for n := r.count(); n > 0; n-- {
		p.FileReferences = append(p.FileReferences, ClassReferences{Class: r.str(), References: r.strs()})
	}
	p.ConvertsTypeParams = r.bool()
	for n := r.count(); n > 0; n-- {
		t := Type{Class: r.tstr(table)}
		for k := r.count(); k > 0; k-- {
			t.Methods = append(t.Methods, Method{Name: r.tstr(table), Sig: r.tstr(table), Decl: r.tstr(table)})
		}
		for k := r.count(); k > 0; k-- {
			t.Reach = append(t.Reach, r.tstr(table))
		}
		p.Types = append(p.Types, t)
	}
	for n := r.count(); n > 0; n-- {
		i := Interface{Class: r.tstr(table)}
		for k := r.count(); k > 0; k-- {
			i.Methods = append(i.Methods, InterfaceMethod{Name: r.tstr(table), Sig: r.tstr(table), Descriptor: r.tstr(table)})
		}
		p.Interfaces = append(p.Interfaces, i)
	}
	p.Assembly = r.bool()
	for n := r.count(); n > 0; n-- {
		p.Linknames = append(p.Linknames, Linkname{Local: r.str(), Target: r.str()})
	}
	for n := r.count(); n > 0; n-- {
		ref := InitRef{Var: r.tstr(table)}
		ref.Edges, ref.Converted = r.edges(table), r.converted(table)
		p.InitRefs = append(p.InitRefs, ref)
	}
	if r.err == nil && r.off != len(s) {
		r.err = errors.New("trailing bytes")
	}
	if r.err != nil {
		return nil, fmt.Errorf("manifest damaged: %w", r.err)
	}
	return p, nil
}

func (w *writer) site(st Site) {
	w.uint(uint64(st.Index))
	w.uint(uint64(st.Line))
	w.str(st.Key)
	w.uint(uint64(st.Guard + 1))
	w.parts(st.Condition)
	w.uint(uint64(len(st.Outcomes)))
	for _, o := range st.Outcomes {
		w.uint(uint64(o.Counter))
		w.uint(uint64(o.Branch))
		w.uint(uint64(o.Role))
		w.str(o.Key)
		w.parts(o.Label)
		w.uint(uint64(o.Routine))
		w.ranges(o.Guarded)
		w.ranges(o.Partly)
	}
}

func (w *writer) strs(ss []string) {
	w.uint(uint64(len(ss)))
	for _, s := range ss {
		w.str(s)
	}
}

func (w *writer) parts(ps []Part) {
	w.uint(uint64(len(ps)))
	for _, p := range ps {
		w.uint(uint64(p.Kind))
		w.str(p.Text)
	}
}

func (w *writer) ranges(rs []LineRange) {
	w.uint(uint64(len(rs)))
	for _, l := range rs {
		w.str(l.File)
		w.uint(uint64(l.First))
		w.uint(uint64(l.Last))
	}
}

type writer struct{ b []byte }

func (w *writer) uint(v uint64) { w.b = binary.AppendUvarint(w.b, v) }

func (w *writer) str(s string) {
	w.uint(uint64(len(s)))
	w.b = append(w.b, s...)
}

func (w *writer) bool(v bool) {
	if v {
		w.b = append(w.b, 1)
	} else {
		w.b = append(w.b, 0)
	}
}

type reader struct {
	s   string
	off int
	err error
}

func (r *reader) uint() uint64 {
	if r.err != nil {
		return 0
	}
	var v uint64
	for shift := uint(0); ; shift += 7 {
		if r.off >= len(r.s) || shift > 63 {
			r.err = errors.New("short varint")
			return 0
		}
		b := r.s[r.off]
		r.off++
		v |= uint64(b&0x7f) << shift
		if b < 0x80 {
			return v
		}
	}
}

func (r *reader) int() int {
	v := r.uint()
	if v > math.MaxInt32 {
		r.err = errors.New("number out of range")
		return 0
	}
	return int(v)
}

func (r *reader) kind() Kind {
	v := r.uint()
	if r.err == nil && (v < uint64(KindType) || v > uint64(KindFile)) {
		r.err = errors.New("bad class kind")
		return 0
	}
	return Kind(v)
}

func (r *reader) edges(table []string) []Edge {
	var out []Edge
	for k := r.count(); k > 0; k-- {
		out = append(out, r.edge(table))
	}
	return out
}

func (r *reader) converted(table []string) []Converted {
	var out []Converted
	for k := r.count(); k > 0; k-- {
		out = append(out, Converted{Type: r.tstr(table), Via: r.tstr(table)})
	}
	return out
}

func (r *reader) edge(table []string) Edge {
	e := Edge{Kind: EdgeKind(r.uint()), Form: Form(r.uint()), Generic: r.bool(), Arity: r.int()}
	if r.err == nil && (e.Kind < EdgeCall || e.Kind > EdgeCreates) {
		r.err = errors.New("bad edge kind")
	}
	if r.err == nil && (e.Form < FormMethod || e.Form > FormUnnamed) {
		r.err = errors.New("bad edge form")
	}
	e.Owner, e.Name, e.Descriptor = r.tstr(table), r.tstr(table), r.tstr(table)
	if e.Form == FormUnnamed {
		e.Sig = r.tstr(table)
	}
	return e
}

func (r *reader) tstr(table []string) string {
	i := r.uint()
	if r.err == nil && i >= uint64(len(table)) {
		r.err = errors.New("string index out of range")
	}
	if r.err != nil {
		return ""
	}
	return table[i]
}

func (r *reader) site() Site {
	st := Site{Index: r.int(), Line: r.int(), Key: r.str(), Guard: r.int() - 1}
	st.Condition = r.parts()
	for n := r.count(); n > 0; n-- {
		o := Outcome{Counter: r.int(), Branch: r.int(), Role: r.role(), Key: r.str()}
		o.Label = r.parts()
		o.Routine = r.routine()
		if r.err == nil && o.Routine != RoutineNone && o.Role != RoleFallThrough {
			r.err = errors.New("routine kind on an outcome that is not FALL_THROUGH")
		}
		if r.err == nil && o.Label != nil && o.Role != RoleCase {
			r.err = errors.New("label on an outcome that is not a CASE")
		}
		o.Guarded = r.ranges()
		o.Partly = r.ranges()
		st.Outcomes = append(st.Outcomes, o)
	}
	return st
}

func (r *reader) role() Role {
	v := r.uint()
	if r.err == nil && (v < uint64(RoleFallThrough) || v > uint64(RoleLoopBody)) {
		r.err = errors.New("bad outcome role")
		return 0
	}
	return Role(v)
}

func (r *reader) routine() Routine {
	v := r.uint()
	if r.err == nil && v > uint64(RoutineThrowOnly) {
		r.err = errors.New("bad routine kind")
		return 0
	}
	return Routine(v)
}

func (r *reader) parts() []Part {
	var out []Part
	for n := r.count(); n > 0; n-- {
		v := r.uint()
		if r.err == nil && (v < uint64(PartCode) || v > uint64(PartPlaceholder)) {
			r.err = errors.New("bad part kind")
			return nil
		}
		out = append(out, Part{Kind: PartKind(v), Text: r.str()})
	}
	return out
}

func (r *reader) ranges() []LineRange {
	var out []LineRange
	for n := r.count(); n > 0; n-- {
		l := LineRange{File: r.str(), First: r.int(), Last: r.int()}
		if r.err == nil && (l.First < 1 || l.First > l.Last) {
			r.err = errors.New("bad line range")
			return nil
		}
		out = append(out, l)
	}
	return out
}

func (r *reader) strs() []string {
	var out []string
	for n := r.count(); n > 0; n-- {
		out = append(out, r.str())
	}
	return out
}

func (r *reader) count() int {
	n := r.int()
	if r.err == nil && n > len(r.s)-r.off {
		r.err = errors.New("count longer than input")
		return 0
	}
	return n
}

func (r *reader) str() string {
	n := r.count()
	if r.err != nil {
		return ""
	}
	s := r.s[r.off : r.off+n]
	r.off += n
	return s
}

func (r *reader) bool() bool {
	if r.err != nil {
		return false
	}
	if r.off >= len(r.s) || r.s[r.off] > 1 {
		r.err = errors.New("bad bool")
		return false
	}
	r.off++
	return r.s[r.off-1] == 1
}

const (
	bodylessPrefix = "function "
	bodylessSuffix = " has no Go body"
)

// BodylessReason is the reason a Skipped entry gives for the function name
// that has no Go body.
func BodylessReason(name string) string { return bodylessPrefix + name + bodylessSuffix }

// Bodyless returns the function name that reason says has no Go body.
func Bodyless(reason string) (name string, ok bool) {
	name, ok = strings.CutPrefix(reason, bodylessPrefix)
	if !ok {
		return "", false
	}
	return strings.CutSuffix(name, bodylessSuffix)
}
