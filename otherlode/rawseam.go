package otherlode

import (
	"reflect"
	"runtime"
	"strings"
	"unsafe"
)

// rawRecord and rawSeam must match the layout of the seam types woven into
// chi and gorilla/mux.
type rawRecord struct {
	slot    int
	verb    string
	route   string
	pattern string
	pc      uintptr
	typ     unsafe.Pointer
	capped  bool
}

type rawSeam struct {
	version int
	reason  string
	size    int
	hits    unsafe.Pointer
	read    func(from int) ([]rawRecord, int, string)
}

const rawSeamVersion = 1

func newRawModule(name, label string, idBase int32, seam *rawSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(name, label, idBase, rawSeamVersion, seam.asHTTP(), mainPath, dirs, index)
}

func (s *rawSeam) asHTTP() *httpSeam {
	out := &httpSeam{version: s.version}
	if s.version != rawSeamVersion {
		return out
	}
	out.reason, out.size, out.hits = s.reason, s.size, s.hits
	if s.read != nil {
		out.read = func(from int) ([]httpRecord, int, string) {
			recs, state, detail := s.read(from)
			conv := make([]httpRecord, len(recs))
			for i, r := range recs {
				conv[i] = r.asHTTP()
			}
			return conv, state, detail
		}
	}
	return out
}

func (r rawRecord) asHTTP() httpRecord {
	h := httpRecord{slot: r.slot, verb: r.verb, route: r.route, pattern: r.pattern}
	if r.capped {
		h.handlerKind = -1
		return h
	}
	h.handlerKind, h.handler, h.handlerFile = nameWords(r.pc, r.typ)
	return h
}

func nameWords(pc uintptr, typ unsafe.Pointer) (kind int, name, file string) {
	if pc != 0 {
		fn := runtime.FuncForPC(pc)
		if fn == nil {
			return 0, "", ""
		}
		file, _ = fn.FileLine(fn.Entry())
		return 1, fn.Name(), file
	}
	if typ == nil {
		return 0, "", ""
	}
	var e any
	(*[2]unsafe.Pointer)(unsafe.Pointer(&e))[0] = typ
	t := reflect.TypeOf(e)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Name() == "" || t.PkgPath() == "" {
		return 0, "", ""
	}
	// Name() returns part of a struct tag when a type argument's tag holds a bracket.
	name, _, _ = strings.Cut(t.String(), "[")
	return 2, t.PkgPath() + name[strings.LastIndexByte(name, '.'):], ""
}
