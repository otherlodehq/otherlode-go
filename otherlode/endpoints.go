package otherlode

import (
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
)

const (
	httpModuleName  = "net-http"
	ginModuleName   = "gin"
	echo4ModuleName = "echo-4"
	echo5ModuleName = "echo-5"
	chi5ModuleName  = "chi-5"
	chi1ModuleName  = "chi-1"
	muxModuleName   = "gorilla-mux"
	grpcModuleName  = "grpc-go"
	httpSeamVersion = 1
	ginIDBase       = 8192
	echo4IDBase     = 16384
	echo5IDBase     = 24576
	chi5IDBase      = 32768
	muxIDBase       = 40960
	chi1IDBase      = 49152
	grpcIDBase      = 57344
)

// httpRecord and httpSeam must match the layout of the seam types woven into
// net/http, gin and echo.
type httpRecord struct {
	slot           int
	verb           string
	route          string
	pattern        string
	handlerKind    int
	handler        string
	handlerFile    string
	registrant     string
	registrantFile string
}

type httpSeam struct {
	version int
	reason  string
	size    int
	hits    unsafe.Pointer
	read    func(from int) ([]httpRecord, int, string)
}

const (
	seamOn = iota
	seamFull
	seamMuxGo121
	seamFailed
	seamRouter
	seamDoubleMount
	seamHandlerAndSubrouter
	seamMatcherAfterSubrouter
	seamTakenOver
)

type endpointLocation struct {
	id                int32
	verb              string
	route             string
	verbatim          string
	framework         string
	handlerClass      *string
	handlerMethod     *string
	handlerDescriptor *string
	registrant        *string
}

type endpointDelta struct {
	id          int32
	firstSeenAt int64
	hitsTotal   int64
}

type disabledModule struct {
	module string
	reason string
	at     int64
	kind   uint64
}

type frameworkMarker struct {
	id      string
	classes []string
	seenAt  int64
}

type endpointState struct {
	slot      int
	records   []httpRecord
	loc       endpointLocation
	version   int
	sent      int
	baseline  uint64
	firstSeen int64
}

type httpModule struct {
	name     string
	label    string
	idBase   int32
	seam     *httpSeam
	hits     []uint64
	namer    *namer
	from     int
	bySlot   map[int]*endpointState
	order    []*endpointState
	disabled *disabledModule
	sentOff  bool
	warned   bool
	index    func() map[string]map[string]string
	indexed  bool
	want     int
}

func newHTTPModule(seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(httpModuleName, "net/http", 0, httpSeamVersion, seam, mainPath, dirs, index)
}

func newGinModule(seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(ginModuleName, "gin", ginIDBase, httpSeamVersion, seam, mainPath, dirs, index)
}

func newEcho4Module(seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(echo4ModuleName, "echo", echo4IDBase, httpSeamVersion, seam, mainPath, dirs, index)
}

func newEcho5Module(seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(echo5ModuleName, "echo", echo5IDBase, httpSeamVersion, seam, mainPath, dirs, index)
}

func newChi5Module(seam *rawSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newRawModule(chi5ModuleName, "chi", chi5IDBase, seam, mainPath, dirs, index)
}

func newChi1Module(seam *rawSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newRawModule(chi1ModuleName, "chi", chi1IDBase, seam, mainPath, dirs, index)
}

func newMuxModule(seam *rawSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newRawModule(muxModuleName, "gorilla/mux", muxIDBase, seam, mainPath, dirs, index)
}

func newGrpcModule(seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	return newModule(grpcModuleName, "grpc-go", grpcIDBase, httpSeamVersion, seam, mainPath, dirs, index)
}

func (m *httpModule) isFramework() bool {
	return m.name == ginModuleName || m.name == echo4ModuleName || m.name == echo5ModuleName || m.name == chi5ModuleName || m.name == chi1ModuleName || m.name == muxModuleName || m.name == grpcModuleName
}

func newModule(name, label string, idBase int32, want int, seam *httpSeam, mainPath, dirs string, index func() map[string]map[string]string) *httpModule {
	m := &httpModule{name: name, label: label, idBase: idBase, seam: seam, bySlot: map[int]*endpointState{}, namer: &namer{mainPath: mainPath, goroot: runtime.GOROOT(), dirs: parseDirs(dirs)}, index: index, want: want}
	if seam.version == want && seam.reason == "" && seam.hits != nil && seam.size > 0 {
		m.hits = unsafe.Slice((*uint64)(seam.hits), seam.size)
	}
	return m
}

func (m *httpModule) off() bool { return m.disabled != nil }

func (m *httpModule) disable(now int64, kind uint64, reason string) {
	if m.disabled == nil {
		m.disabled = &disabledModule{module: m.name, reason: reason, at: now, kind: kind}
	}
}

func (m *httpModule) poll(now int64) {
	defer func() {
		if p := recover(); p != nil {
			m.disable(now, disabledAdviceFailed, "reading the routes of "+m.label+" failed: "+printable(manifest.DropTags(toString(p))))
		}
	}()
	if m.isFramework() && m.seam.version == 0 {
		m.disable(now, disabledHookUnmatched, "not woven")
		return
	}
	if m.seam.version != m.want {
		m.disable(now, disabledAdviceFailed, "the "+m.label+" endpoint seam has version "+strconv.Itoa(m.seam.version)+", and this runtime reads version "+strconv.Itoa(m.want))
		return
	}
	if m.seam.reason != "" {
		m.disable(now, disabledHookUnmatched, m.seam.reason)
		return
	}
	if m.seam.read == nil {
		m.disable(now, disabledAdviceFailed, "the "+m.label+" endpoint seam has no reader")
		return
	}
	lost := m.isFramework() && len(m.hits) > 0 && readCounter(m.hits, 0) > 0
	recs, state, detail := m.seam.read(m.from)
	m.from += len(recs)
	if len(recs) > 0 && !m.indexed {
		m.namer.index, m.indexed = m.index(), true
	}
	touched := map[int]bool{}
	for _, rec := range recs {
		ep := m.bySlot[rec.slot]
		if ep == nil {
			ep = &endpointState{slot: rec.slot}
			m.bySlot[rec.slot] = ep
			m.order = append(m.order, ep)
		}
		ep.records = append(ep.records, rec)
		touched[rec.slot] = true
	}
	for _, ep := range m.order {
		if touched[ep.slot] {
			ep.loc = m.location(ep)
			ep.version++
		}
	}
	switch state {
	case seamFull:
		m.disable(now, disabledTooManyRoutes, "no counter was left for the route "+printable(detail)+", so "+m.label+" counts no route")
	case seamMuxGo121:
		m.disable(now, disabledRoutesNotCount, "GODEBUG httpmuxgo121=1 makes net/http match routes by its Go 1.21 rules, which have no pattern to count")
	case seamRouter:
		m.disable(now, disabledRoutesNotCount, "an echo router of type "+printable(manifest.DropTags(detail))+" is in use, and "+m.label+" counts the routes of its default router only")
	case seamDoubleMount:
		m.disable(now, disabledRoutesNotCount, "a "+m.label+" router is served under two different prefixes, one of them "+printable(detail)+", and "+m.label+" counts no route")
	case seamHandlerAndSubrouter:
		m.disable(now, disabledRoutesNotCount, "a "+m.label+" route "+printable(detail)+" has a handler and a sub-router, and "+m.label+" counts no route")
	case seamMatcherAfterSubrouter:
		m.disable(now, disabledRoutesNotCount, "a "+m.label+" route "+printable(detail)+" has a matcher after its sub-router, and "+m.label+" counts no route")
	case seamTakenOver:
		m.disable(now, disabledRoutesNotCount, "a "+m.label+" route "+printable(detail)+" served a request that another route had matched, and "+m.label+" counts no route")
	case seamFailed:
		m.disable(now, disabledAdviceFailed, "registering a route in "+m.label+" failed: "+printable(manifest.DropTags(detail)))
	case seamOn:
	default:
		m.disable(now, disabledAdviceFailed, "the routes of "+m.label+" are in state "+strconv.Itoa(state)+", which this runtime does not read")
	}
	if lost && state != seamFull {
		m.disable(now, disabledAdviceFailed, "a request matched a "+m.label+" route that has no counter")
	}
}

func (m *httpModule) location(ep *endpointState) endpointLocation {
	first := ep.records[0]
	loc := endpointLocation{id: m.idBase + int32(ep.slot), verb: first.verb, route: first.route, verbatim: first.pattern, framework: m.name}
	type answer struct{ class, method, descriptor string }
	var handlers []answer
	var registrants []string
	ambiguous := false
	for _, r := range ep.records {
		if r.handlerKind == -1 {
			ambiguous = true
			continue
		}
		class, method, desc := m.namer.handler(r.handlerKind, r.handler, r.handlerFile)
		a := answer{class, method, desc}
		if !contains(handlers, a) {
			handlers = append(handlers, a)
		}
		reg := m.namer.registrant(r.registrant, r.registrantFile)
		if !contains(registrants, reg) {
			registrants = append(registrants, reg)
		}
	}
	classes := map[string]bool{}
	for _, h := range handlers {
		classes[h.class] = true
	}
	if ambiguous || len(classes) > 1 || len(registrants) > 1 {
		return loc
	}
	if len(handlers) > 0 && handlers[0].class != "" {
		loc.handlerClass = &handlers[0].class
		if len(handlers) == 1 && handlers[0].method != "" {
			loc.handlerMethod, loc.handlerDescriptor = &handlers[0].method, &handlers[0].descriptor
		}
	}
	if len(registrants) == 1 && registrants[0] != "" {
		loc.registrant = &registrants[0]
	}
	return loc
}

func contains[T comparable](s []T, v T) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func (m *httpModule) pending() []*endpointState {
	var out []*endpointState
	for _, ep := range m.order {
		if ep.sent < ep.version {
			out = append(out, ep)
		}
	}
	return out
}

func (m *httpModule) disabledPending() bool { return m.disabled != nil && !m.sentOff }

func parseMarkers(table string, seenAt int64) []frameworkMarker {
	var out []frameworkMarker
	for _, line := range strings.Split(table, "\n") {
		if id, classes, ok := strings.Cut(line, "\t"); ok && id != "" {
			out = append(out, frameworkMarker{id: id, classes: strings.Split(classes, ","), seenAt: seenAt})
		}
	}
	return out
}

func splitRules(raw string) []string {
	var out []string
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimRight(strings.TrimSpace(s), "/"); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (c *classState) methods() map[string]string {
	out := make(map[string]string, len(c.probes))
	for _, p := range c.probes {
		out[p.Method] = p.Descriptor
	}
	return out
}
