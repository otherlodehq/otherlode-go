package otherlodetest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.otherlode.dev/go/internal/attach"
	"go.otherlode.dev/go/internal/wiredec"
)

const (
	probeMethod = 1
	probeBranch = 2

	roleTaken       = 1
	roleFallThrough = 2
	roleCase        = 3
	roleDefault     = 4
	roleLoopBody    = 5

	routineThrowOnly   = 2
	routineErrorReturn = 4

	partString      = 2
	partPlaceholder = 3
)

type probeID struct{ class, index int32 }

type probe struct {
	id          probeID
	kind        uint64
	class       string
	method      string
	descriptor  string
	line        int
	generated   bool
	branchIndex int32
	branchKey   string
}

type outcome struct {
	role      Role
	label     string
	condition string
	routine   string
}

type endpointInfo struct {
	id            int32
	verb          string
	route         string
	pattern       string
	handlerClass  string
	handlerMethod string
	registrant    string
}

type skipEntry struct{ class, reason string }

type model struct {
	mu        sync.Mutex
	rejected  error
	probes    map[probeID]*probe
	order     []*probe
	outcomes  map[probeID]outcome
	hits      map[probeID]int64
	skipped   []skipEntry
	endpoints map[int32]*endpointInfo
	epHits    map[int32]int64
	disabled  []DisabledModule
	lastSeq   int64
	complete  bool
}

func newModel() *model {
	return &model{probes: map[probeID]*probe{}, outcomes: map[probeID]outcome{}, hits: map[probeID]int64{}, endpoints: map[int32]*endpointInfo{}, epHits: map[int32]int64{}}
}

func (m *model) accept(path string, body []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var err error
	switch path {
	case attach.ManifestPath:
		var msg *wiredec.Message
		if msg, err = wiredec.DecodeManifest(body); err == nil {
			m.addManifest(msg)
		}
	case attach.DeltaPath:
		var msg *wiredec.Message
		if msg, err = wiredec.DecodeDeltaBatch(body); err == nil {
			m.addBatch(msg)
		}
	default:
		err = fmt.Errorf("no decoder for this path")
	}
	if err != nil {
		err = &RejectedPayloadError{Path: path, Err: err}
		if m.rejected == nil {
			m.rejected = err
		}
	}
	return err
}

func (m *model) addManifest(msg *wiredec.Message) {
	for _, p := range msg.Msgs(3) {
		id := probeID{int32(p.Int(1)), int32(p.Int(2))}
		if _, seen := m.probes[id]; seen {
			continue
		}
		pr := &probe{id: id, kind: p.Uint(3), class: p.Str(4), method: p.Str(5), descriptor: p.Str(6), line: int(p.Int(7)),
			generated: p.Has(16), branchIndex: int32(p.Int(8)), branchKey: p.Str(18)}
		m.probes[id] = pr
		m.order = append(m.order, pr)
		for _, site := range p.Msgs(20) {
			cond := parts(site.Msgs(6))
			for _, o := range site.Msgs(4) {
				m.outcomes[probeID{id.class, int32(o.Int(1))}] = outcome{role: roleName(o.Uint(2)), label: parts(o.Msgs(6)), condition: cond, routine: routineName(o)}
			}
		}
	}
	for _, s := range msg.Msgs(4) {
		e := skipEntry{s.Str(1), s.Str(2)}
		if !slices.Contains(m.skipped, e) {
			m.skipped = append(m.skipped, e)
		}
	}
	for _, e := range msg.Msgs(6) {
		id := int32(e.Int(1))
		m.endpoints[id] = &endpointInfo{id: id, verb: e.Str(2), route: e.Str(3), pattern: e.Str(4), handlerClass: e.Str(7), handlerMethod: e.Str(8), registrant: e.Str(11)}
	}
	for _, d := range msg.Msgs(7) {
		dm := DisabledModule{Module: d.Str(1), Reason: d.Str(2)}
		if !slices.Contains(m.disabled, dm) {
			m.disabled = append(m.disabled, dm)
		}
	}
}

func (m *model) addBatch(msg *wiredec.Message) {
	for _, d := range msg.Msgs(2) {
		id := probeID{int32(d.Int(1)), int32(d.Int(2))}
		m.hits[id] = max(m.hits[id], d.Int(5))
	}
	for _, d := range msg.Msgs(3) {
		id := int32(d.Int(1))
		m.epHits[id] = max(m.epHits[id], d.Int(3))
	}
	if seq := msg.Int(6); seq >= m.lastSeq {
		m.lastSeq, m.complete = seq, msg.Bool(8)
	}
}

func roleName(r uint64) Role {
	switch r {
	case roleTaken:
		return RoleElse
	case roleFallThrough:
		return RoleThen
	case roleCase:
		return RoleCase
	case roleDefault:
		return RoleDefault
	case roleLoopBody:
		return RoleLoop
	}
	return Role("role " + strconv.FormatUint(r, 10))
}

func routineName(o *wiredec.Message) string {
	switch o.Uint(7) {
	case routineThrowOnly:
		return "throw-only"
	case routineErrorReturn:
		return "error-return"
	case 0:
		return ""
	}
	return "routine " + strconv.FormatUint(o.Uint(7), 10)
}

func parts(ps []*wiredec.Message) string {
	var b strings.Builder
	for _, p := range ps {
		switch p.Uint(1) {
		case partString:
			b.WriteString(strconv.Quote(p.Str(2)))
		case partPlaceholder:
			b.WriteString("func(){...}")
		default:
			b.WriteString(p.Str(2))
		}
	}
	return b.String()
}
