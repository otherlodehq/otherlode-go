package otherlode

import (
	"slices"
	"testing"

	"go.otherlode.dev/go/internal/pbtest"
)

func ptr(s string) *string { return &s }

func TestDeltaBatchFields(t *testing.T) {
	b := deltaBatch{
		resource: resource{
			serviceName: "orders", serviceVersion: ptr("1.2"), instanceID: "i-1", environment: ptr(""),
			runID: "r-1", serviceNamespace: ptr("shop"), testRun: true, agentVersion: "v0.1.0",
			flushIntervalSecs: 60, manifestConfirmed: true,
		},
		deltas:             []probeDelta{{classID: 3, probeIndex: 0, firstSeenAt: 1700000000000, hitsTotal: 7}},
		payloadSequence:    4,
		countsPendingSince: 1700000000001,
		flushComplete:      true,
	}
	m := pbtest.MustParse(b.marshal())
	r := m.Msg(1)
	if r.Str(1) != "orders" || r.Str(2) != "1.2" || r.Str(3) != "i-1" || !r.Has(4) || r.Str(4) != "" || r.Str(5) != "r-1" ||
		r.Str(6) != "shop" || r.Uint(7) != 1 || r.Str(8) != "v0.1.0" || r.Uint(10) != 60 || r.Uint(11) != 1 {
		t.Fatalf("resource %v", r)
	}
	if r.Has(9) {
		t.Fatal("fields_stripped set")
	}
	d := m.Msgs(2)
	if len(d) != 1 || d[0].Uint(1) != 3 || d[0].Has(2) || d[0].Uint(3) != kindMethod || d[0].Int(4) != 1700000000000 || d[0].Int(5) != 7 {
		t.Fatalf("deltas %v", d)
	}
	if m.Int(6) != 4 || m.Int(7) != 1700000000001 || m.Uint(8) != 1 || m.Has(9) || m.Has(4) {
		t.Fatalf("batch %v", m)
	}
}

func TestAbsentOptionalsAreNotSent(t *testing.T) {
	m := pbtest.MustParse((&deltaBatch{resource: resource{serviceName: "s"}}).marshal())
	r := m.Msg(1)
	for _, f := range []int{2, 4, 6} {
		if r.Has(f) {
			t.Fatalf("field %d present", f)
		}
	}
}

func TestManifestFields(t *testing.T) {
	mf := probeManifest{
		resource: resource{serviceName: "orders", runID: "r"},
		probes: []probeLocation{{
			classID: 1, probeIndex: 2, className: "example.com/o.Service", method: "Place.func1",
			descriptor: "func(int, string)", line: 12, lambda: true, static: true, paramNames: []string{"", "id"},
		}},
		skipped:            []skippedClass{{className: "example.com/c", reason: "cgo package", skippedAt: 5}},
		classes:            []classLocation{{classID: 1, sourceFile: "service.go", goKind: goKindType}, {classID: 2, sourceFile: "total.go", goKind: goKindFile}},
		payloadSequence:    1,
		countsPendingSince: 0,
	}
	m := pbtest.MustParse(mf.marshal())
	p := m.Msgs(3)
	if len(p) != 1 || p[0].Uint(1) != 1 || p[0].Uint(2) != 2 || p[0].Uint(3) != kindMethod || p[0].Str(4) != "example.com/o.Service" ||
		p[0].Str(5) != "Place.func1" || p[0].Str(6) != "func(int, string)" || p[0].Uint(7) != 12 || p[0].Uint(19) != 1 || p[0].Uint(22) != 1 {
		t.Fatalf("probe %v", p)
	}
	if got := p[0].Strs(23); !slices.Equal(got, []string{"", "id"}) {
		t.Fatalf("parameter names %q", got)
	}
	s := m.Msgs(4)
	if len(s) != 1 || s[0].Str(1) != "example.com/c" || s[0].Str(2) != "cgo package" || s[0].Int(3) != 5 {
		t.Fatalf("skipped %v", s)
	}
	c := m.Msgs(8)
	if len(c) != 2 || c[0].Uint(1) != 1 || c[0].Str(4) != "service.go" || c[0].Uint(8) != 1 || c[1].Uint(1) != 2 || c[1].Uint(8) != 2 {
		t.Fatalf("classes %v", c)
	}
	if m.Msg(14).Str(1) != "orders" || m.Int(17) != 1 || m.Has(18) || m.Uint(21) != 1 || m.Has(20) || m.Has(24) || m.Has(13) || m.Has(15) || m.Has(23) {
		t.Fatalf("manifest %v", m)
	}
}

func TestEveryResourceCarriesPlatformGo(t *testing.T) {
	if got := pbtest.MustParse((&probeManifest{resource: resource{serviceName: "s"}}).marshal()).Msg(14).Uint(12); got != 2 {
		t.Fatalf("manifest platform %d", got)
	}
	if got := pbtest.MustParse((&deltaBatch{resource: resource{serviceName: "s"}}).marshal()).Msg(1).Uint(12); got != 2 {
		t.Fatalf("batch platform %d", got)
	}
}
