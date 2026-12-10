// Package manifest encodes what the build tool learned about one woven
// package, in the form the runtime reads back.
package manifest

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// Version is the format version that Encode writes and Decode accepts.
const Version = 2

// Package is one compiled package inside the include rules.
type Package struct {
	Path string
	// Skip is non-empty when the package was not woven, and says why.
	Skip string
	// Counters is the length of the package's counter array.
	Counters int
	Classes  []Class
	Skipped  []Skipped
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
	Probes     []Probe
}

// Probe is one function entry. Counter indexes the package's counter array.
type Probe struct {
	Counter    int
	Method     string
	Descriptor string
	Line       int
	Lambda     bool
	Static     bool
	ParamNames []string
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
	w.str(p.Skip)
	w.uint(uint64(p.Counters))
	w.uint(uint64(len(p.Classes)))
	for _, c := range p.Classes {
		w.str(c.Name)
		w.str(c.SourceFile)
		w.uint(uint64(c.Kind))
		w.uint(uint64(len(c.Probes)))
		for _, pr := range c.Probes {
			w.uint(uint64(pr.Counter))
			w.str(pr.Method)
			w.str(pr.Descriptor)
			w.uint(uint64(pr.Line))
			w.bool(pr.Lambda)
			w.bool(pr.Static)
			w.uint(uint64(len(pr.ParamNames)))
			for _, n := range pr.ParamNames {
				w.str(n)
			}
		}
	}
	w.uint(uint64(len(p.Skipped)))
	for _, s := range p.Skipped {
		w.str(s.Class)
		w.str(s.Reason)
	}
	return string(w.b)
}

// Decode reads a package that Encode wrote from a valid Package. It returns
// an error when the string is damaged or holds a value out of range.
func Decode(s string) (*Package, error) {
	r := reader{s: s}
	if v := r.uint(); r.err == nil && v != Version {
		return nil, fmt.Errorf("manifest format %d, want %d", v, Version)
	}
	p := &Package{Path: r.str(), Skip: r.str(), Counters: r.int()}
	for n := r.count(); n > 0; n-- {
		c := Class{Name: r.str(), SourceFile: r.str(), Kind: r.kind()}
		for m := r.count(); m > 0; m-- {
			pr := Probe{Counter: r.int(), Method: r.str(), Descriptor: r.str(), Line: r.int(), Lambda: r.bool(), Static: r.bool()}
			for k := r.count(); k > 0; k-- {
				pr.ParamNames = append(pr.ParamNames, r.str())
			}
			if r.err == nil && pr.Counter >= p.Counters {
				return nil, fmt.Errorf("probe %s counter %d of %d", pr.Method, pr.Counter, p.Counters)
			}
			c.Probes = append(c.Probes, pr)
		}
		p.Classes = append(p.Classes, c)
	}
	for n := r.count(); n > 0; n-- {
		p.Skipped = append(p.Skipped, Skipped{Class: r.str(), Reason: r.str()})
	}
	if r.err == nil && r.off != len(s) {
		r.err = errors.New("trailing bytes")
	}
	if r.err != nil {
		return nil, fmt.Errorf("manifest damaged: %w", r.err)
	}
	return p, nil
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
