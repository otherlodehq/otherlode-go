package otherlode

import (
	"errors"
	"math"
	"math/rand/v2"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"go.otherlode.dev/go/internal/manifest"
)

const (
	maxProbesPerManifest = 5000
	maxDeltasPerBatch    = 20000
	maxManifestElements  = 100_000
	maxManifestBytes     = 16 << 20
	oversizeReason       = "too large to report: its manifest entries exceed the ingest limits"
)

type classState struct {
	id         int32
	name       string
	source     string
	kind       manifest.Kind
	packages   []manifest.GoPackage
	probes     []manifest.Probe
	interfaces []string
	edges      [][]wireEdge
	outside    []outsideCaller
	references []string
	slots      []slot
	counters   []uint64
	baseline   []uint64
	firstSeen  []int64
	confirmed  bool
	bytes      int
	elements   int
}

const finalWait = 5 * time.Second

// finalWait includes this, so a stderr that nobody reads cannot hold the exit past it.
const finalWarnWait = 100 * time.Millisecond

type run struct {
	mu                sync.Mutex
	sinkErr           error
	res               resource
	send              func(path string, body []byte) error
	once              func(path string, body []byte) error
	stopSending       func()
	exiting           atomic.Bool
	attached          atomic.Bool
	arrived           atomic.Bool
	finalErr          error
	exitWarn          func(string)
	quiet             bool
	final             chan chan struct{}
	finalWait         time.Duration
	now               func() int64
	warn              func(string)
	classes           []*classState
	callees           *calleeIndex
	edges             edgeStats
	gate              gate
	callEdgesRecorded bool
	skipped           []skippedClass
	skipDone          bool

	listing      bool
	listed       bool
	depsDone     bool
	deps         []dependency
	externals    []externalClass
	nothing      []nothingToProbe
	refPaths     map[string]struct{}
	leadElements int

	seq                  int64
	hitsPendingSince     int64
	manifestPendingSince int64
	acceptedSeq          int64
	acceptedPending      int64

	mods        []*httpModule
	markers     []frameworkMarker
	markersDone bool
	include     []string
	exclude     []string
	maxProbes   int
	maxDeltas   int
	maxElements int
	maxBytes    int
	flushStart  int64
}

func newRun(t *linkedTable, res resource, send func(string, []byte) error, now func() int64, warn func(string), bi *debug.BuildInfo) *run {
	r := &run{res: res, send: send, now: now, warn: warn, exitWarn: warn, final: make(chan chan struct{}, 1), finalWait: finalWait, maxProbes: maxProbesPerManifest, maxDeltas: maxDeltasPerBatch,
		maxElements: maxManifestElements, maxBytes: maxManifestBytes}
	started := now()
	r.include, r.exclude = splitRules(t.include), splitRules(t.exclude)
	decoded := make([]*manifest.Package, len(t.entries))
	decodeErr := make([]error, len(t.entries))
	for i, e := range t.entries {
		if e.manifest != nil && *e.manifest != "" {
			decoded[i], decodeErr[i] = manifest.Decode(*e.manifest)
		}
	}
	for i, e := range t.entries {
		if p := decoded[i]; p == nil || p.Skip != "" {
			r.skipPackage(e.path)
		}
	}
	r.indexPackages(decoded)
	for i, e := range t.entries {
		if e.manifest == nil || *e.manifest == "" {
			r.skipped = append(r.skipped, skippedClass{className: e.path, reason: "package was not woven", skippedAt: started})
			continue
		}
		p, err := decoded[i], decodeErr[i]
		if err != nil {
			r.skipped = append(r.skipped, skippedClass{className: e.path, reason: "package manifest unreadable: " + err.Error(), skippedAt: started})
			continue
		}
		r.addFileReferences(p)
		if p.Skip != "" {
			r.skipped = append(r.skipped, skippedClass{className: e.path, reason: p.Skip, skippedAt: started})
			continue
		}
		for _, s := range p.Skipped {
			r.skipped = append(r.skipped, skippedClass{className: s.Class, reason: s.Reason, skippedAt: started})
		}
		if p.Counters > 0 && e.counters == nil {
			r.skipped = append(r.skipped, skippedClass{className: e.path, reason: "package counters missing", skippedAt: started})
			continue
		}
		var counters []uint64
		if p.Counters > 0 {
			counters = unsafe.Slice((*uint64)(e.counters), p.Counters)
		}
		r.addPackage(p, counters, started)
	}
	r.dropEdgesToUndeclaredClasses()
	r.callees.link()
	r.edges.unlabelled, r.edges.linknameMisses = r.callees.unlabelled, r.callees.linknameMisses
	r.gate = r.computeGate(t)
	r.callees = nil
	if n := r.edges.unresolved; n > 0 {
		warn(strconv.Itoa(n) + " call edges name a function the manifests do not declare, so they are not reported")
	}
	for _, p := range decoded {
		if p != nil {
			for _, c := range p.Classes {
				for i := range c.Probes {
					c.Probes[i].Edges, c.Probes[i].Converted = nil, nil
				}
			}
			p.Types, p.Interfaces = nil, nil
		}
	}
	r.markers = parseMarkers(t.markers, started)
	mainPath := ""
	if bi != nil {
		mainPath = bi.Path
	}
	if t.http != nil {
		if p := t.http(); p != nil {
			r.mods = append(r.mods, newHTTPModule((*httpSeam)(p), mainPath, t.dirs, r.classIndex))
		}
	}
	if t.gin != nil {
		r.mods = append(r.mods, newGinModule((*httpSeam)(t.gin), mainPath, t.dirs, r.classIndex))
	}
	if t.echo4 != nil {
		r.mods = append(r.mods, newEcho4Module((*httpSeam)(t.echo4), mainPath, t.dirs, r.classIndex))
	}
	if t.echo5 != nil {
		r.mods = append(r.mods, newEcho5Module((*httpSeam)(t.echo5), mainPath, t.dirs, r.classIndex))
	}
	if t.chi5 != nil {
		r.mods = append(r.mods, newChi5Module((*rawSeam)(t.chi5), mainPath, t.dirs, r.classIndex))
	}
	if t.chi1 != nil {
		r.mods = append(r.mods, newChi1Module((*rawSeam)(t.chi1), mainPath, t.dirs, r.classIndex))
	}
	if t.mux != nil {
		r.mods = append(r.mods, newMuxModule((*rawSeam)(t.mux), mainPath, t.dirs, r.classIndex))
	}
	if t.grpc != nil {
		r.mods = append(r.mods, newGrpcModule((*httpSeam)(t.grpc), mainPath, t.dirs, r.classIndex))
	}
	scope := make([]string, len(t.entries))
	for i, e := range t.entries {
		scope[i] = e.path
	}
	r.setBuild(bi, scope, userHome())
	return r
}

func (r *run) applyCallEdgesRecorded(requested bool) {
	if !requested || r.gate.hasReason(gateTestBinary) {
		return
	}
	if !r.gate.pass {
		r.warn("OTHERLODE_CALL_EDGES_RECORDED is true, but this run does not report its call edges as recorded: " + r.gate.failures())
		return
	}
	r.callEdgesRecorded = true
}

func (r *run) pollModules(now int64) {
	for _, m := range r.mods {
		m.poll(now)
	}
}

func (r *run) disabledPending() bool {
	for _, m := range r.mods {
		if m.disabledPending() {
			return true
		}
	}
	return false
}

func (r *run) disabledModules() []disabledModule {
	var out []disabledModule
	for _, m := range r.mods {
		if m.disabledPending() {
			out = append(out, *m.disabled)
		}
	}
	return out
}

func (r *run) classIndex() map[string]map[string]string {
	out := make(map[string]map[string]string, len(r.classes))
	for _, c := range r.classes {
		if m, ok := out[c.name]; ok {
			for k, v := range c.methods() {
				m[k] = v
			}
			continue
		}
		out[c.name] = c.methods()
	}
	return out
}

func (r *run) addPackage(p *manifest.Package, counters []uint64, started int64) {
	r.indexPackages([]*manifest.Package{p})
	for _, c := range p.Classes {
		cs := &classState{
			id:         int32(len(r.classes) + 1),
			name:       c.Name,
			source:     c.SourceFile,
			kind:       c.Kind,
			packages:   c.Packages,
			references: c.References,
			probes:     c.Probes,
			slots:      layout(c.Probes),
			counters:   counters,
		}
		r.callees.link()
		cs.interfaces = r.callees.interfaceNames(c.Name)
		cs.outside = r.callees.outsideOf(c)
		r.edges.unlabelled = r.callees.unlabelled
		sentBefore := r.edges.sent
		for _, pr := range c.Probes {
			cs.edges = append(cs.edges, r.resolveEdges(pr))
		}
		cs.baseline = make([]uint64, len(cs.slots))
		cs.firstSeen = make([]int64, len(cs.slots))
		over := func() bool {
			cs.bytes, cs.elements = weight(cs)
			return r.baseBytes(false, false)+cs.bytes > r.maxBytes || 1+cs.elements > r.maxElements
		}
		tooBig := over()
		if tooBig && r.edges.sent > sentBefore {
			r.edges.dropped += r.edges.sent - sentBefore
			r.edges.sent = sentBefore
			cs.edges = nil
			if tooBig = over(); !tooBig {
				r.warn(c.Name + " is reported without its call edges: with them its manifest entries exceed the ingest limits on encoded bytes or elements")
			}
		}
		if tooBig {
			r.skipped = append(r.skipped, skippedClass{className: c.Name, reason: oversizeReason, skippedAt: started})
			r.warn(c.Name + " is reported as skipped: its manifest entries alone exceed the ingest limits on encoded bytes or elements, so its functions are not reported")
			continue
		}
		r.classes = append(r.classes, cs)
		r.noteReferences(c.References)
		for _, p := range c.Probes {
			r.noteReferences(p.References)
		}
	}
}

func (c *classState) classReferences() classRefs {
	return classRefs{classID: c.id, references: c.references}
}

func (c *classState) location() classLocation {
	l := classLocation{classID: c.id, sourceFile: c.source, packages: c.packages, interfaces: c.interfaces}
	switch c.kind {
	case manifest.KindType:
		l.goKind = goKindType
	case manifest.KindFile:
		l.goKind = goKindFile
	}
	return l
}

type slot struct {
	counter int
	probe   int
	site    int
	outcome int
}

func (s slot) branch() bool { return s.site >= 0 }

func layout(probes []manifest.Probe) []slot {
	out := make([]slot, len(probes))
	for i, p := range probes {
		out[i] = slot{counter: p.Counter, probe: i, site: -1}
	}
	for i, p := range probes {
		for j, st := range p.Sites {
			for k, o := range st.Outcomes {
				out = append(out, slot{counter: o.Counter, probe: i, site: j, outcome: k})
			}
		}
	}
	return out
}

func locations(c *classState) []probeLocation {
	slots := layout(c.probes)
	out := make([]probeLocation, len(slots))
	for i, s := range slots {
		p := c.probes[s.probe]
		l := probeLocation{classID: c.id, probeIndex: int32(i), kind: kindMethod, className: c.name, method: p.Method,
			descriptor: p.Descriptor, line: int32(p.Line), generated: p.Generated}
		if s.branch() {
			st := p.Sites[s.site]
			o := st.Outcomes[s.outcome]
			l.kind, l.line, l.branchIndex, l.branchKey, l.siteIndex = kindBranch, int32(st.Line), int32(o.Branch), o.Key, int32(st.Index)
		} else {
			l.lambda, l.static, l.paramNames, l.sites, l.references = p.Lambda, p.Static, p.ParamNames, p.Sites, p.References
			if s.probe < len(c.outside) {
				l.outside = c.outside[s.probe]
			}
			if s.probe < len(c.edges) {
				l.calls = c.edges[s.probe]
			}
		}
		out[i] = l
	}
	return out
}

func weight(c *classState) (bytes, elements int) {
	// Repeated fields encode one after another, so a class adds exactly
	// its own entries' bytes to any manifest.
	m := probeManifest{classes: []classLocation{c.location()}, probes: locations(c)}
	elements = 1 + len(c.packages) + len(c.interfaces)
	if len(c.references) > 0 {
		m.classRefs = []classRefs{c.classReferences()}
		elements += 1 + len(c.references)
	}
	for i, p := range c.probes {
		elements += 1 + len(p.ParamNames) + len(p.References)
		if i < len(c.edges) {
			elements += len(c.edges[i])
		}
		if i < len(c.outside) && c.outside[i].kind != 0 {
			elements++
		}
		for _, st := range p.Sites {
			elements += 1 + len(st.Condition)
			for _, o := range st.Outcomes {
				elements += 2 + len(o.Label) + len(o.Guarded) + len(o.Partly)
			}
		}
	}
	return len(m.marshal()) - len((&probeManifest{}).marshal()), elements
}

func (r *run) baseBytes(skipped, deps bool) int {
	m := probeManifest{resource: r.res, payloadSequence: math.MaxInt64, countsPendingSince: math.MaxInt64, listed: true, callEdgesRecorded: true,
		include: r.include, exclude: r.exclude}
	m.resource.manifestConfirmed = true
	if skipped {
		m.skipped = r.skipped
	}
	if deps {
		m.dependencies, m.externals, m.nothing = r.deps, r.externals, r.nothing
	}
	return len(m.marshal())
}

//go:norace
func readCounter(c []uint64, i int) uint64 { return c[i] }

func (r *run) pendingSince() int64 {
	switch {
	case r.hitsPendingSince == 0:
		return r.manifestPendingSince
	case r.manifestPendingSince == 0:
		return r.hitsPendingSince
	}
	return min(r.hitsPendingSince, r.manifestPendingSince)
}

func refused(err error) bool {
	var se *sendError
	return errors.As(err, &se) && se.refused
}

func (r *run) loop(interval time.Duration) {
	jitter := time.NewTimer(rand.N(interval))
	select {
	case <-jitter.C:
	case done := <-r.final:
		r.safeFinalFlush(done)
		return
	}
	t := time.NewTicker(interval)
	for {
		select {
		case done := <-r.final:
			r.safeFinalFlush(done)
			return
		default:
		}
		r.safeFlush()
		select {
		case <-t.C:
		case done := <-r.final:
			r.safeFinalFlush(done)
			return
		}
	}
}

func (r *run) exitHook() {
	defer func() { recover() }()
	r.exiting.Store(true)
	if r.stopSending != nil {
		r.stopSending()
	}
	wait := time.NewTimer(max(r.finalWait-finalWarnWait, 0))
	defer wait.Stop()
	done := make(chan struct{})
	select {
	case r.final <- done:
	default:
		return
	}
	select {
	case <-done:
		if r.finalErr != nil {
			r.finalWarn("no report from this run was accepted; the final one failed: " + r.finalErr.Error())
		}
	case <-wait.C:
		r.finalWarn("no report from this run was accepted; the final one had no answer within " + r.finalWait.String())
	}
}

func (r *run) finalWarn(s string) {
	if r.arrived.Load() || r.quiet || r.attached.Load() {
		return
	}
	written := make(chan struct{})
	go func() {
		defer close(written)
		defer func() { recover() }()
		r.exitWarn(s)
	}()
	wait := time.NewTimer(finalWarnWait)
	defer wait.Stop()
	select {
	case <-written:
	case <-wait.C:
	}
}

func (r *run) safeFinalFlush(done chan struct{}) {
	defer close(done)
	r.mu.Lock()
	defer r.mu.Unlock()
	defer func() {
		if p := recover(); p != nil {
			r.finalErr = errors.New("flush failed: " + printable(toString(p)))
		}
	}()
	r.finalErr = r.finalFlush()
}

func (r *run) finalFlush() error {
	if r.once != nil {
		r.send = r.once
	}
	start := r.now()
	r.flushStart = start
	r.pollModules(start)
	for _, ch := range r.manifestChunks() {
		if err := r.sendManifest(ch, start); err != nil {
			return err
		}
	}
	r.manifestPendingSince = 0
	batches := r.hitBatches(start)
	if r.disabledPending() {
		for _, ch := range r.manifestChunks() {
			if err := r.sendManifest(ch, start); err != nil {
				return err
			}
		}
	}
	for _, b := range batches {
		if b.size() == 0 {
			continue
		}
		if err := r.sendDelta(b.deltas, b.eps, false); err != nil {
			return err
		}
		for _, h := range b.hits {
			h.class.baseline[h.probe] = h.value
		}
		for _, h := range b.epHits {
			h.ep.baseline = h.value
		}
	}
	r.hitsPendingSince = 0
	return r.sendBatch(nil, nil, true, true)
}

func (r *run) safeFlush() {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer func() {
		if p := recover(); p != nil {
			if r.hitsPendingSince == 0 {
				r.hitsPendingSince = r.flushStart
			}
			if r.manifestPendingSince == 0 {
				r.manifestPendingSince = r.flushStart
			}
			r.warn("flush failed outside its own send guards, will retry next flush: " + printable(toString(p)))
		}
	}()
	r.flush()
}

func toString(v any) string {
	if e, ok := v.(error); ok {
		return e.Error()
	}
	if s, ok := v.(string); ok {
		return s
	}
	return "panic"
}

func (r *run) flush() {
	start := r.now()
	r.flushStart = start
	r.pollModules(start)
	warnOff := func() {
		for _, m := range r.mods {
			if d := m.disabled; d != nil && !m.warned {
				m.warned = true
				r.warn("endpoint module " + d.module + " disabled itself: " + d.reason)
			}
		}
	}
	warnOff()
	pendingAtStart := r.pendingSince() != 0
	hitsWerePending := r.hitsPendingSince != 0
	allConfirmed, manifestOutage := true, false

	manifestOK := true
	sendManifests := func() {
		for _, ch := range r.manifestChunks() {
			err := r.sendManifest(ch, start)
			if err == nil {
				continue
			}
			manifestOK, allConfirmed = false, false
			manifestOutage = !refused(err)
			r.deliveryWarn("manifest export failed, will retry next flush: " + err.Error())
			if r.manifestPendingSince == 0 {
				r.manifestPendingSince = start
			}
			break
		}
	}
	sendManifests()
	if manifestOK {
		r.manifestPendingSince = 0
	}

	deltaOutage := r.sendHits(start, pendingAtStart, hitsWerePending, &allConfirmed, func() {
		warnOff()
		if manifestOK && r.disabledPending() {
			sendManifests()
			if manifestOK {
				r.manifestPendingSince = 0
			}
		}
	})
	if !manifestOutage && !deltaOutage && r.acceptedSeq != 0 && (r.pendingSince() == 0) != (r.acceptedPending == 0) {
		if err := r.heartbeat(false); err != nil {
			r.deliveryWarn("heartbeat export failed, will retry next flush: " + err.Error())
		}
	}
}

type endpointRef struct {
	ep      *endpointState
	version int
	loc     endpointLocation
}

type chunk struct {
	classes  []*classState
	skipped  bool
	deps     bool
	markers  bool
	disabled bool
	eps      []endpointRef
}

func (c chunk) lead() bool { return c.skipped || c.deps || c.markers || c.disabled }

func (r *run) leadWeight(c chunk) (bytes, elements int) {
	m := probeManifest{}
	if c.markers {
		m.markers = r.markers
		for _, k := range r.markers {
			elements += 1 + len(k.classes)
		}
	}
	if c.disabled {
		m.disabled = r.disabledModules()
		elements += len(m.disabled)
	}
	if c.skipped {
		elements += len(r.skipped)
	}
	if c.deps {
		elements += r.leadElements
	}
	return len(m.marshal()) - len((&probeManifest{}).marshal()), elements
}

func (r *run) endpointWeight(loc endpointLocation) int {
	m := probeManifest{endpoints: []endpointLocation{loc}}
	return len(m.marshal()) - len((&probeManifest{}).marshal())
}

func (r *run) manifestChunks() []chunk {
	var out []chunk
	cur := chunk{skipped: !r.skipDone && len(r.skipped) > 0, deps: r.listing && !r.depsDone, markers: !r.markersDone && len(r.markers) > 0}
	cur.disabled = r.disabledPending()
	leadBytes, leadElements := r.leadWeight(cur)
	probes, size, elements := 0, r.baseBytes(cur.skipped, cur.deps)+leadBytes, 1+len(r.include)+len(r.exclude)+leadElements
	next := func() {
		out = append(out, cur)
		cur, probes, size, elements = chunk{}, 0, r.baseBytes(false, false), 1+len(r.include)+len(r.exclude)
	}
	for _, c := range r.classes {
		if c.confirmed {
			continue
		}
		over := size+c.bytes > r.maxBytes || elements+c.elements > r.maxElements
		if (len(cur.classes) > 0 && (over || probes+len(c.slots) > r.maxProbes)) || (cur.lead() && len(cur.classes) == 0 && over) {
			next()
		}
		cur.classes = append(cur.classes, c)
		probes, size, elements = probes+len(c.slots), size+c.bytes, elements+c.elements
	}
	for _, mod := range r.mods {
		for _, ep := range mod.pending() {
			w := r.endpointWeight(ep.loc)
			if (len(cur.classes) > 0 || len(cur.eps) > 0 || cur.lead()) && (size+w > r.maxBytes || elements+1 > r.maxElements) {
				next()
			}
			cur.eps = append(cur.eps, endpointRef{ep: ep, version: ep.version, loc: ep.loc})
			size, elements = size+w, elements+1
		}
	}
	if len(cur.classes) > 0 || len(cur.eps) > 0 || cur.lead() {
		out = append(out, cur)
	}
	return out
}

func (r *run) sendManifest(ch chunk, start int64) error {
	m := probeManifest{resource: r.res, listed: r.listed, callEdgesRecorded: r.callEdgesRecorded, include: r.include, exclude: r.exclude}
	for _, c := range ch.classes {
		m.classes = append(m.classes, c.location())
		m.probes = append(m.probes, locations(c)...)
		if len(c.references) > 0 {
			m.classRefs = append(m.classRefs, c.classReferences())
		}
	}
	if ch.skipped {
		m.skipped = r.skipped
	}
	if ch.deps {
		m.dependencies, m.externals, m.nothing = r.deps, r.externals, r.nothing
	}
	if ch.markers {
		m.markers = r.markers
	}
	var sentOff []*httpModule
	if ch.disabled {
		m.disabled = r.disabledModules()
		for _, mod := range r.mods {
			if mod.disabledPending() {
				sentOff = append(sentOff, mod)
			}
		}
	}
	for _, e := range ch.eps {
		m.endpoints = append(m.endpoints, e.loc)
	}
	r.seq++
	m.payloadSequence, m.countsPendingSince = r.seq, r.pendingSince()
	if err := r.send(manifestPath, m.marshal()); err != nil {
		return err
	}
	r.accepted(m.payloadSequence, m.countsPendingSince)
	for _, c := range ch.classes {
		c.confirmed = true
	}
	if ch.skipped {
		r.skipDone = true
	}
	if ch.deps {
		r.depsDone = true
	}
	if ch.markers {
		r.markersDone = true
	}
	for _, mod := range sentOff {
		mod.sentOff = true
	}
	for _, e := range ch.eps {
		e.ep.sent = e.version
	}
	if len(ch.classes) > 0 {
		r.res.manifestConfirmed = true
	}
	return nil
}

func (r *run) accepted(seq, pending int64) {
	r.arrived.Store(true)
	if seq > r.acceptedSeq {
		r.acceptedSeq, r.acceptedPending = seq, pending
	}
}

func slotKind(s slot) uint64 {
	if s.branch() {
		return kindBranch
	}
	return kindMethod
}

type hit struct {
	class *classState
	probe int
	value uint64
}

type endpointHit struct {
	ep    *endpointState
	value uint64
}

type hitBatch struct {
	deltas []probeDelta
	hits   []hit
	eps    []endpointDelta
	epHits []endpointHit
}

func (b *hitBatch) size() int { return len(b.deltas) + len(b.eps) }

func (r *run) hitBatches(start int64) []hitBatch {
	var out []hitBatch
	var cur hitBatch
	for _, c := range r.classes {
		if !c.confirmed {
			continue
		}
		for i, p := range c.slots {
			v := readCounter(c.counters, p.counter)
			if v == c.baseline[i] {
				continue
			}
			if c.firstSeen[i] == 0 && v > 0 {
				c.firstSeen[i] = start
			}
			if cur.size() == r.maxDeltas {
				out = append(out, cur)
				cur = hitBatch{}
			}
			cur.deltas = append(cur.deltas, probeDelta{classID: c.id, probeIndex: int32(i), kind: slotKind(p), firstSeenAt: c.firstSeen[i], hitsTotal: int64(v)})
			cur.hits = append(cur.hits, hit{class: c, probe: i, value: v})
		}
	}
	for _, mod := range r.mods {
		if mod.off() {
			continue
		}
		type read struct {
			ep *endpointState
			v  uint64
		}
		var reads []read
		for _, ep := range mod.order {
			if ep.sent == 0 || ep.slot <= 0 || ep.slot >= len(mod.hits) {
				continue
			}
			if v := readCounter(mod.hits, ep.slot); v > ep.baseline {
				reads = append(reads, read{ep, v})
			}
		}
		mod.poll(start)
		if !mod.off() {
			for _, rd := range reads {
				if rd.ep.firstSeen == 0 {
					rd.ep.firstSeen = start
				}
				if cur.size() == r.maxDeltas {
					out = append(out, cur)
					cur = hitBatch{}
				}
				cur.eps = append(cur.eps, endpointDelta{id: rd.ep.loc.id, firstSeenAt: rd.ep.firstSeen, hitsTotal: int64(rd.v)})
				cur.epHits = append(cur.epHits, endpointHit{ep: rd.ep, value: rd.v})
			}
		}
	}
	return append(out, cur)
}

func (r *run) sendHits(start int64, pendingAtStart, hitsWerePending bool, allConfirmed *bool, afterRead func()) (outage bool) {
	fail := func(what string, err error, hits bool) bool {
		*allConfirmed = false
		if hits && r.hitsPendingSince == 0 {
			r.hitsPendingSince = start
		}
		r.deliveryWarn(what + " export failed, will retry next flush: " + err.Error())
		return !refused(err)
	}
	if pendingAtStart {
		if err := r.heartbeat(false); err != nil && fail("heartbeat", err, false) {
			return true
		}
	}
	batches := r.hitBatches(start)
	afterRead()
	hitsOK := true
	for i, b := range batches {
		hits := b.size() > 0
		complete := !hitsWerePending && i == len(batches)-1 && *allConfirmed
		if err := r.sendDelta(b.deltas, b.eps, complete); err != nil {
			if hits {
				hitsOK = false
			}
			if fail("delta", err, hits) {
				return true
			}
			continue
		}
		for _, h := range b.hits {
			h.class.baseline[h.probe] = h.value
		}
		for _, h := range b.epHits {
			h.ep.baseline = h.value
		}
	}
	if !hitsOK {
		return false
	}
	r.hitsPendingSince = 0
	if hitsWerePending {
		if err := r.heartbeat(*allConfirmed); err != nil && fail("heartbeat", err, false) {
			return true
		}
	}
	return false
}

func (r *run) heartbeat(complete bool) error { return r.sendDelta(nil, nil, complete) }

func (r *run) sendDelta(deltas []probeDelta, eps []endpointDelta, complete bool) error {
	return r.sendBatch(deltas, eps, complete, false)
}

func (r *run) sendBatch(deltas []probeDelta, eps []endpointDelta, complete, final bool) error {
	r.seq++
	b := deltaBatch{resource: r.res, deltas: deltas, endpointDeltas: eps, payloadSequence: r.seq, countsPendingSince: r.pendingSince(), flushComplete: complete, finalFlush: final}
	if err := r.send(deltaPath, b.marshal()); err != nil {
		return err
	}
	r.accepted(b.payloadSequence, b.countsPendingSince)
	return nil
}

func (r *run) deliveryWarn(s string) {
	if !r.quiet && !r.exiting.Load() && !r.attached.Load() {
		r.warn(s)
	}
}
