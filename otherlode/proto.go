package otherlode

import "encoding/binary"

const (
	kindMethod = 1

	platformGo = 2
	goKindType = 1
	goKindFile = 2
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
	firstSeenAt int64
	hitsTotal   int64
}

type deltaBatch struct {
	resource           resource
	deltas             []probeDelta
	payloadSequence    int64
	countsPendingSince int64
	flushComplete      bool
}

type probeLocation struct {
	classID    int32
	probeIndex int32
	className  string
	method     string
	descriptor string
	line       int32
	lambda     bool
	static     bool
	paramNames []string
}

type classLocation struct {
	classID    int32
	sourceFile string
	goKind     uint64
}

type skippedClass struct {
	className string
	reason    string
	skippedAt int64
}

type probeManifest struct {
	resource           resource
	probes             []probeLocation
	skipped            []skippedClass
	classes            []classLocation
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
			e.varint(3, kindMethod)
			e.int64(4, d.firstSeenAt)
			e.int64(5, d.hitsTotal)
		})
	}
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
			e.varint(3, kindMethod)
			e.str(4, p.className)
			e.str(5, p.method)
			e.str(6, p.descriptor)
			e.int64(7, int64(p.line))
			e.bool(19, p.lambda)
			e.bool(22, p.static)
			for _, n := range p.paramNames {
				e.always(23, n)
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
			e.str(4, c.sourceFile)
			e.varint(8, c.goKind)
		})
	}
	e.msg(14, m.resource.encode)
	e.int64(17, m.payloadSequence)
	e.int64(18, m.countsPendingSince)
	e.bool(21, true)
	return e.b
}
