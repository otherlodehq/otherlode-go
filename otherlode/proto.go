package otherlode

import (
	"encoding/binary"
	"strings"
	"unicode/utf8"

	"go.otherlode.dev/go/internal/manifest"
)

const (
	kindMethod = 1
	kindBranch = 2

	platformGo = 2
	goKindType = 1
	goKindFile = 2

	goGeneratedFile = 14

	callCreates = 1

	identityGoModule   = 4
	discoveryBuildInfo = 3

	discoveryRegistration = 1
	templatePath          = 1

	disabledAdviceFailed   = 2
	disabledHookUnmatched  = 5
	disabledRoutesNotCount = 7
	disabledTooManyRoutes  = 8
)

type resource struct {
	serviceName       string
	serviceVersion    *string
	instanceID        string
	environment       *string
	runID             string
	serviceNamespace  *string
	testRun           bool
	agentVersion      string
	flushIntervalSecs int32
	manifestConfirmed bool
}

type probeDelta struct {
	classID     int32
	probeIndex  int32
	kind        uint64
	firstSeenAt int64
	hitsTotal   int64
}

type deltaBatch struct {
	resource           resource
	deltas             []probeDelta
	endpointDeltas     []endpointDelta
	payloadSequence    int64
	countsPendingSince int64
	flushComplete      bool
	finalFlush         bool
}

type probeLocation struct {
	classID     int32
	probeIndex  int32
	kind        uint64
	className   string
	method      string
	descriptor  string
	line        int32
	lambda      bool
	static      bool
	paramNames  []string
	sites       []manifest.Site
	branchIndex int32
	branchKey   string
	siteIndex   int32
	generated   bool
	references  []string
	calls       []wireEdge
	outside     outsideCaller
}

type classLocation struct {
	classID    int32
	sourceFile string
	goKind     uint64
	packages   []manifest.GoPackage
	interfaces []string
}

type skippedClass struct {
	className string
	reason    string
	skippedAt int64
}

type classRefs struct {
	classID    int32
	references []string
}

type probeManifest struct {
	resource           resource
	probes             []probeLocation
	skipped            []skippedClass
	classes            []classLocation
	classRefs          []classRefs
	dependencies       []dependency
	externals          []externalClass
	nothing            []nothingToProbe
	endpoints          []endpointLocation
	disabled           []disabledModule
	markers            []frameworkMarker
	include, exclude   []string
	listed             bool
	callEdgesRecorded  bool
	payloadSequence    int64
	countsPendingSince int64
}

type enc struct{ b []byte }

func (e *enc) tag(field, wire int) { e.b = binary.AppendUvarint(e.b, uint64(field)<<3|uint64(wire)) }

func (e *enc) varint(field int, v uint64) {
	if v == 0 {
		return
	}
	e.tag(field, 0)
	e.b = binary.AppendUvarint(e.b, v)
}

func (e *enc) present(field int, v uint64) {
	e.tag(field, 0)
	e.b = binary.AppendUvarint(e.b, v)
}

func (e *enc) int64(field int, v int64) { e.varint(field, uint64(v)) }

func (e *enc) bool(field int, v bool) {
	if v {
		e.varint(field, 1)
	}
}

func (e *enc) bytes(field int, v []byte) {
	e.tag(field, 2)
	e.b = binary.AppendUvarint(e.b, uint64(len(v)))
	e.b = append(e.b, v...)
}

func (e *enc) str(field int, v string) {
	if v != "" {
		e.always(field, v)
	}
}

func (e *enc) always(field int, v string) {
	if !utf8.ValidString(v) {
		v = strings.ToValidUTF8(v, "\uFFFD")
	}
	e.tag(field, 2)
	e.b = binary.AppendUvarint(e.b, uint64(len(v)))
	e.b = append(e.b, v...)
}

func (e *enc) optional(field int, v *string) {
	if v != nil {
		e.always(field, *v)
	}
}

func (e *enc) msg(field int, f func(*enc)) {
	var sub enc
	f(&sub)
	e.bytes(field, sub.b)
}

func (r *resource) encode(e *enc) {
	e.str(1, r.serviceName)
	e.optional(2, r.serviceVersion)
	e.str(3, r.instanceID)
	e.optional(4, r.environment)
	e.str(5, r.runID)
	e.optional(6, r.serviceNamespace)
	e.bool(7, r.testRun)
	e.str(8, r.agentVersion)
	e.int64(10, int64(r.flushIntervalSecs))
	e.bool(11, r.manifestConfirmed)
	e.varint(12, platformGo)
}

func (b *deltaBatch) marshal() []byte {
	var e enc
	e.msg(1, b.resource.encode)
	for i := range b.deltas {
		d := &b.deltas[i]
		e.msg(2, func(e *enc) {
			e.int64(1, int64(d.classID))
			e.int64(2, int64(d.probeIndex))
			e.varint(3, d.kind)
			e.int64(4, d.firstSeenAt)
			e.int64(5, d.hitsTotal)
		})
	}
	for i := range b.endpointDeltas {
		d := &b.endpointDeltas[i]
		e.msg(3, func(e *enc) {
			e.int64(1, int64(d.id))
			e.int64(2, d.firstSeenAt)
			e.int64(3, d.hitsTotal)
		})
	}
	e.bool(4, b.finalFlush)
	e.int64(6, b.payloadSequence)
	e.int64(7, b.countsPendingSince)
	e.bool(8, b.flushComplete)
	return e.b
}

func (m *probeManifest) marshal() []byte {
	var e enc
	for i := range m.probes {
		p := &m.probes[i]
		e.msg(3, func(e *enc) {
			e.int64(1, int64(p.classID))
			e.int64(2, int64(p.probeIndex))
			e.varint(3, p.kind)
			e.str(4, p.className)
			e.str(5, p.method)
			e.str(6, p.descriptor)
			e.int64(7, int64(p.line))
			if p.generated {
				e.varint(16, goGeneratedFile)
			}
			if p.kind == kindBranch {
				e.present(8, uint64(p.branchIndex))
				if p.branchKey != "" {
					e.always(18, p.branchKey)
				}
				e.present(21, uint64(p.siteIndex))
				return
			}
			for _, r := range p.references {
				e.always(17, r)
			}
			e.bool(19, p.lambda)
			for _, st := range p.sites {
				e.msg(20, func(e *enc) { encodeSite(e, st) })
			}
			e.bool(22, p.static)
			for _, n := range p.paramNames {
				e.always(23, n)
			}
			if p.outside.kind != 0 {
				e.msg(27, func(e *enc) {
					e.varint(1, p.outside.kind)
					e.str(2, p.outside.typeName)
				})
			}
			for _, c := range p.calls {
				e.msg(14, func(e *enc) {
					e.str(1, c.class)
					e.str(2, c.method)
					e.str(3, c.descriptor)
					e.bool(4, c.virtual)
					if c.creates {
						e.varint(5, callCreates)
					}
				})
			}
		})
	}
	for i := range m.skipped {
		s := &m.skipped[i]
		e.msg(4, func(e *enc) {
			e.str(1, s.className)
			e.str(2, s.reason)
			e.int64(3, s.skippedAt)
		})
	}
	for i := range m.classes {
		c := &m.classes[i]
		e.msg(8, func(e *enc) {
			e.int64(1, int64(c.classID))
			for _, n := range c.interfaces {
				e.always(3, n)
			}
			e.str(4, c.sourceFile)
			e.varint(8, c.goKind)
			for _, g := range c.packages {
				e.msg(9, func(e *enc) {
					e.str(1, g.Path)
					e.str(2, g.Name)
				})
			}
		})
	}
	for i := range m.dependencies {
		d := &m.dependencies[i]
		e.msg(10, func(e *enc) {
			e.int64(1, int64(d.id))
			e.msg(2, func(e *enc) {
				e.always(2, d.module)
				e.str(3, d.version)
			})
			e.varint(3, identityGoModule)
			e.str(4, d.location)
			e.varint(5, discoveryBuildInfo)
		})
	}
	for i := range m.classRefs {
		c := &m.classRefs[i]
		e.msg(11, func(e *enc) {
			e.int64(1, int64(c.classID))
			for _, r := range c.references {
				e.always(2, r)
			}
		})
	}
	for i := range m.externals {
		x := &m.externals[i]
		e.msg(12, func(e *enc) {
			e.always(1, x.name)
			e.present(2, uint64(x.dependencyID))
		})
	}
	for i := range m.endpoints {
		l := &m.endpoints[i]
		e.msg(6, func(e *enc) {
			e.int64(1, int64(l.id))
			e.str(2, l.verb)
			e.str(3, l.route)
			e.str(4, l.verbatim)
			e.str(5, l.framework)
			e.varint(6, discoveryRegistration)
			e.optional(7, l.handlerClass)
			e.optional(8, l.handlerMethod)
			e.optional(9, l.handlerDescriptor)
			e.varint(10, templatePath)
			e.optional(11, l.registrant)
		})
	}
	for i := range m.disabled {
		d := &m.disabled[i]
		e.msg(7, func(e *enc) {
			e.str(1, d.module)
			e.str(2, d.reason)
			e.int64(3, d.at)
			e.varint(4, d.kind)
		})
	}
	for i := range m.markers {
		k := &m.markers[i]
		e.msg(22, func(e *enc) {
			e.str(1, k.id)
			for _, c := range k.classes {
				e.always(2, c)
			}
			e.int64(3, k.seenAt)
		})
	}
	if len(m.include) > 0 || len(m.exclude) > 0 {
		e.msg(27, func(e *enc) {
			for _, p := range m.include {
				e.always(1, p)
			}
			for _, p := range m.exclude {
				e.always(2, p)
			}
		})
	}
	e.bool(13, true)
	e.bool(15, m.listed)
	for i := range m.nothing {
		n := &m.nothing[i]
		e.msg(26, func(e *enc) {
			e.always(1, n.name)
			for _, r := range n.references {
				e.always(2, r)
			}
		})
	}
	e.msg(14, m.resource.encode)
	e.int64(17, m.payloadSequence)
	e.int64(18, m.countsPendingSince)
	e.bool(21, true)
	e.bool(28, m.callEdgesRecorded)
	return e.b
}

func encodeSite(e *enc, st manifest.Site) {
	e.int64(1, int64(st.Index))
	if st.Key != "" {
		e.always(2, st.Key)
	}
	e.int64(3, int64(st.Line))
	for _, o := range st.Outcomes {
		e.msg(4, func(e *enc) { encodeOutcome(e, o) })
	}
	if st.Guard >= 0 {
		e.present(5, uint64(st.Guard))
	}
	for _, p := range st.Condition {
		e.msg(6, func(e *enc) { encodePart(e, p) })
	}
}

func encodeOutcome(e *enc, o manifest.Outcome) {
	e.int64(1, int64(o.Branch))
	e.varint(2, wireRole(o.Role))
	for _, l := range o.Guarded {
		e.msg(4, func(e *enc) { encodeRange(e, l) })
	}
	for _, l := range o.Partly {
		e.msg(5, func(e *enc) { encodeRange(e, l) })
	}
	for _, p := range o.Label {
		e.msg(6, func(e *enc) { encodePart(e, p) })
	}
	e.varint(7, wireRoutine(o.Routine))
}

func encodePart(e *enc, p manifest.Part) {
	e.varint(1, wirePart(p.Kind))
	e.str(2, p.Text)
}

func encodeRange(e *enc, l manifest.LineRange) {
	e.str(1, l.File)
	e.int64(2, int64(l.First))
	e.int64(3, int64(l.Last))
}

func wireRole(r manifest.Role) uint64 {
	switch r {
	case manifest.RoleTaken:
		return 1
	case manifest.RoleFallThrough:
		return 2
	case manifest.RoleCase:
		return 3
	case manifest.RoleDefault:
		return 4
	case manifest.RoleLoopBody:
		return 5
	}
	return 0
}

func wireRoutine(r manifest.Routine) uint64 {
	switch r {
	case manifest.RoutineThrowOnly:
		return 2
	case manifest.RoutineErrorReturn:
		return 4
	}
	return 0
}

func wirePart(k manifest.PartKind) uint64 {
	switch k {
	case manifest.PartCode:
		return 1
	case manifest.PartStringLiteral:
		return 2
	case manifest.PartPlaceholder:
		return 3
	}
	return 0
}
