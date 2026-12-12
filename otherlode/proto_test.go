package otherlode

import (
	"slices"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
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
		deltas:             []probeDelta{{classID: 3, probeIndex: 0, kind: kindMethod, firstSeenAt: 1700000000000, hitsTotal: 7}},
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
			classID: 1, probeIndex: 2, kind: kindMethod, className: "example.com/o.Service", method: "Place.func1",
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

func TestBranchProbeFields(t *testing.T) {
	mf := probeManifest{probes: []probeLocation{{
		classID: 1, probeIndex: 3, kind: kindBranch, className: "a.T", method: "M", descriptor: "func()", line: 9,
		branchIndex: 0, branchKey: "ab", siteIndex: 0,
	}, {
		classID: 1, probeIndex: 4, kind: kindBranch, className: "a.T", method: "M", descriptor: "func()", line: 9,
		branchIndex: 1, siteIndex: 0,
	}}}
	p := pbtest.MustParse(mf.marshal()).Msgs(3)
	if len(p) != 2 || p[0].Uint(3) != 2 || !p[0].Has(8) || p[0].Uint(8) != 0 || p[0].Str(18) != "ab" || !p[0].Has(21) || p[0].Uint(21) != 0 || p[0].Uint(7) != 9 {
		t.Fatalf("branch probe %v", p[0])
	}
	if p[1].Has(18) || p[1].Uint(8) != 1 || !p[1].Has(21) {
		t.Fatalf("unkeyed branch probe %v", p[1])
	}
	for _, f := range []int{19, 20, 22, 23} {
		if p[0].Has(f) {
			t.Errorf("branch probe carries field %d", f)
		}
	}
}

func TestBranchSitesOnMethodProbe(t *testing.T) {
	sites := []manifest.Site{{
		Index: 0, Line: 5, Key: "k0", Guard: -1,
		Condition: []manifest.Part{{Kind: manifest.PartCode, Text: "x > "}, {Kind: manifest.PartStringLiteral, Text: "s"}, {Kind: manifest.PartPlaceholder}},
		Outcomes: []manifest.Outcome{
			{Branch: 0, Role: manifest.RoleFallThrough, Routine: manifest.RoutineErrorReturn, Guarded: []manifest.LineRange{{File: "f.go", First: 6, Last: 7}}},
			{Branch: 1, Role: manifest.RoleTaken, Partly: []manifest.LineRange{{File: "f.go", First: 8, Last: 8}}},
		},
	}, {
		Index: 1, Line: 12, Guard: 0,
		Outcomes: []manifest.Outcome{
			{Branch: 2, Role: manifest.RoleCase, Label: []manifest.Part{{Kind: manifest.PartCode, Text: "case "}, {Kind: manifest.PartStringLiteral}}, Routine: manifest.RoutineNone},
			{Branch: 3, Role: manifest.RoleDefault},
		},
	}, {
		Index: 2, Line: 20, Key: "k2", Guard: 3,
		Outcomes: []manifest.Outcome{{Branch: 4, Role: manifest.RoleLoopBody, Key: "b4"}, {Branch: 5, Role: manifest.RoleFallThrough, Routine: manifest.RoutineThrowOnly}},
	}}
	mf := probeManifest{probes: []probeLocation{{classID: 1, kind: kindMethod, className: "a.T", method: "M", descriptor: "func()", line: 4, sites: sites}}}
	p := pbtest.MustParse(mf.marshal()).Msgs(3)[0].Msgs(20)
	if len(p) != 3 {
		t.Fatalf("sites %v", p)
	}
	s0 := p[0]
	if s0.Str(2) != "k0" || s0.Uint(3) != 5 || s0.Has(5) || len(s0.Msgs(4)) != 2 || len(s0.Msgs(6)) != 3 || s0.Has(7) {
		t.Fatalf("site 0 %v", s0)
	}
	c := s0.Msgs(6)
	if c[0].Uint(1) != 1 || c[0].Str(2) != "x > " || c[1].Uint(1) != 2 || c[1].Str(2) != "s" || c[2].Uint(1) != 3 || c[2].Has(2) {
		t.Fatalf("condition %v", c)
	}
	o := s0.Msgs(4)
	if o[0].Uint(2) != 2 || o[0].Uint(7) != 4 || o[0].Has(3) || o[0].Has(5) || o[0].Has(6) || o[0].Has(8) {
		t.Fatalf("outcome 0 %v", o[0])
	}
	if g := o[0].Msgs(4); len(g) != 1 || g[0].Str(1) != "f.go" || g[0].Uint(2) != 6 || g[0].Uint(3) != 7 {
		t.Fatalf("guarded %v", g)
	}
	if o[1].Uint(1) != 1 || o[1].Uint(2) != 1 || o[1].Has(7) || o[1].Has(4) || len(o[1].Msgs(5)) != 1 {
		t.Fatalf("outcome 1 %v", o[1])
	}
	s1 := p[1]
	if s1.Uint(1) != 1 || s1.Has(2) || !s1.Has(5) || s1.Uint(5) != 0 || s1.Has(6) {
		t.Fatalf("site 1 %v", s1)
	}
	o = s1.Msgs(4)
	if o[0].Uint(2) != 3 || o[0].Has(7) || o[0].Has(3) || len(o[0].Msgs(6)) != 2 || o[0].Msgs(6)[1].Has(2) || o[1].Uint(2) != 4 {
		t.Fatalf("site 1 outcomes %v", o)
	}
	s2 := p[2]
	o = s2.Msgs(4)
	if s2.Str(2) != "k2" || s2.Uint(5) != 3 || o[0].Uint(2) != 5 || o[1].Uint(2) != 2 || o[1].Uint(7) != 2 {
		t.Fatalf("site 2 %v", s2)
	}
}

func TestWireCodesDifferFromManifestCodes(t *testing.T) {
	roles := map[manifest.Role]uint64{manifest.RoleTaken: 1, manifest.RoleFallThrough: 2, manifest.RoleCase: 3, manifest.RoleDefault: 4, manifest.RoleLoopBody: 5}
	for r, want := range roles {
		if got := wireRole(r); got != want {
			t.Errorf("role %d: wire %d, want %d", r, got, want)
		}
	}
	if wireRoutine(manifest.RoutineErrorReturn) != 4 || wireRoutine(manifest.RoutineThrowOnly) != 2 || wireRoutine(manifest.RoutineNone) != 0 {
		t.Error("routine mapping")
	}
	for k, want := range map[manifest.PartKind]uint64{manifest.PartCode: 1, manifest.PartStringLiteral: 2, manifest.PartPlaceholder: 3} {
		if got := wirePart(k); got != want {
			t.Errorf("part %d: wire %d, want %d", k, got, want)
		}
	}
}

func TestBranchDeltaKind(t *testing.T) {
	b := deltaBatch{deltas: []probeDelta{{classID: 1, probeIndex: 0, kind: kindMethod, hitsTotal: 1}, {classID: 1, probeIndex: 1, kind: kindBranch, hitsTotal: 2}}}
	d := pbtest.MustParse(b.marshal()).Msgs(2)
	if d[0].Uint(3) != 1 || d[1].Uint(3) != 2 {
		t.Fatalf("deltas %v", d)
	}
}

func TestStringsOnTheWireAreValidUTF8(t *testing.T) {
	bad := "a\x89b"
	m := probeManifest{resource: resource{serviceName: bad}, probes: []probeLocation{{className: bad, method: bad, paramNames: []string{bad}}}}
	msg := pbtest.MustParse(m.marshal())
	for _, s := range []string{msg.Msg(14).Str(1), msg.Msgs(3)[0].Str(4), msg.Msgs(3)[0].Str(5), msg.Msgs(3)[0].Strs(23)[0]} {
		if s != "a\uFFFDb" {
			t.Errorf("string %q", s)
		}
	}
}

func TestGeneratedProbesCarryGeneratedBy(t *testing.T) {
	c := &classState{id: 1, name: "a.T", probes: []manifest.Probe{
		{Counter: 0, Method: "Gen", Generated: true, Sites: []manifest.Site{{Index: 0, Line: 5, Guard: -1, Outcomes: []manifest.Outcome{
			{Counter: 2, Branch: 0, Role: manifest.RoleFallThrough}, {Counter: 3, Branch: 1, Role: manifest.RoleTaken}}}}},
		{Counter: 1, Method: "Hand", Sites: []manifest.Site{{Index: 0, Line: 9, Guard: -1, Outcomes: []manifest.Outcome{
			{Counter: 4, Branch: 2, Role: manifest.RoleFallThrough}, {Counter: 5, Branch: 3, Role: manifest.RoleTaken}}}}},
	}}
	p := pbtest.MustParse((&probeManifest{probes: locations(c)}).marshal()).Msgs(3)
	if len(p) != 6 {
		t.Fatalf("probes %v", p)
	}
	for i, want := range map[int]bool{0: true, 1: false, 2: true, 3: true, 4: false, 5: false} {
		if got := p[i].Has(16); got != want || (want && p[i].Uint(16) != 14) {
			t.Errorf("probe %d (kind %d, %s): field 16 present %v, value %d", i, p[i].Uint(3), p[i].Str(5), got, p[i].Uint(16))
		}
	}
}

func TestClassPackagesEncodeInOrder(t *testing.T) {
	mf := probeManifest{classes: []classLocation{{
		classID: 1, sourceFile: "a.go", goKind: goKindType,
		packages: []manifest.GoPackage{{Path: "example.com/a", Name: "a"}, {Path: "math/rand/v2", Name: "rand"}, {Path: "time"}},
	}, {classID: 2, sourceFile: "b.go", goKind: goKindFile}}}
	c := pbtest.MustParse(mf.marshal()).Msgs(8)
	got := c[0].Msgs(9)
	if len(got) != 3 || got[0].Str(1) != "example.com/a" || got[0].Str(2) != "a" || got[1].Str(1) != "math/rand/v2" || got[1].Str(2) != "rand" ||
		got[2].Str(1) != "time" || got[2].Has(2) {
		t.Fatalf("packages %v", got)
	}
	if c[1].Has(9) {
		t.Fatalf("class without packages sends %v", c[1])
	}
}
