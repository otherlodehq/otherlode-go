package otherlodetest

import (
	"encoding/binary"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.otherlode.dev/go/internal/attach"
)

type pb struct{ b []byte }

func (w *pb) varint(field int, v uint64) *pb {
	w.b = binary.AppendUvarint(w.b, uint64(field)<<3)
	w.b = binary.AppendUvarint(w.b, v)
	return w
}

func (w *pb) bytes(field int, v []byte) *pb {
	w.b = binary.AppendUvarint(w.b, uint64(field)<<3|2)
	w.b = binary.AppendUvarint(w.b, uint64(len(v)))
	w.b = append(w.b, v...)
	return w
}

func (w *pb) str(field int, v string) *pb { return w.bytes(field, []byte(v)) }

func methodProbe(class, idx int, name, method string, extra ...func(*pb)) []byte {
	w := (&pb{}).varint(1, uint64(class)).varint(2, uint64(idx)).varint(3, 1).str(4, name).str(5, method).str(6, "func()").varint(7, 10)
	for _, e := range extra {
		e(w)
	}
	return w.b
}

func branchProbe(class, idx int, name, method string, line, branch int, extra ...func(*pb)) []byte {
	w := (&pb{}).varint(1, uint64(class)).varint(2, uint64(idx)).varint(3, 2).str(4, name).str(5, method).str(6, "func()").varint(7, uint64(line)).
		varint(8, uint64(branch)).varint(21, 0)
	for _, e := range extra {
		e(w)
	}
	return w.b
}

func generated(w *pb) { w.varint(16, 14) }

func site(line int, cond string, outcomes ...[]byte) func(*pb) {
	return func(w *pb) {
		s := (&pb{}).varint(1, 0).varint(3, uint64(line)).bytes(6, (&pb{}).varint(1, 1).str(2, cond).b)
		for _, o := range outcomes {
			s.bytes(4, o)
		}
		w.bytes(20, s.b)
	}
}

func outcomeMsg(branch, role int, routine uint64) []byte {
	w := (&pb{}).varint(1, uint64(branch)).varint(2, uint64(role))
	if routine != 0 {
		w.varint(7, routine)
	}
	return w.b
}

func manifest(parts ...func(*pb)) []byte {
	w := &pb{}
	for _, p := range parts {
		p(w)
	}
	return w.b
}

func withProbes(ps ...[]byte) func(*pb) {
	return func(w *pb) {
		for _, p := range ps {
			w.bytes(3, p)
		}
	}
}

func withSkipped(class, reason string) func(*pb) {
	return func(w *pb) { w.bytes(4, (&pb{}).str(1, class).str(2, reason).b) }
}

func withEndpoint(id int, verb, route string) func(*pb) {
	return func(w *pb) {
		w.bytes(6, (&pb{}).varint(1, uint64(id)).str(2, verb).str(3, route).str(4, verb+" "+route).str(5, "net-http").b)
	}
}

func withDisabled(reason string) func(*pb) {
	return func(w *pb) { w.bytes(7, (&pb{}).str(1, "net-http").str(2, reason).varint(4, 7).b) }
}

func batch(seq int, complete bool, deltas ...[]byte) []byte {
	w := &pb{}
	for _, d := range deltas {
		w.bytes(2, d)
	}
	w.varint(6, uint64(seq))
	if complete {
		w.varint(8, 1)
	}
	return w.b
}

func delta(class, idx int, hits uint64) []byte {
	return (&pb{}).varint(1, uint64(class)).varint(2, uint64(idx)).varint(3, 1).varint(5, hits).b
}

func epBatch(seq int, deltas ...[]byte) []byte {
	w := &pb{}
	for _, d := range deltas {
		w.bytes(3, d)
	}
	return w.varint(6, uint64(seq)).varint(8, 1).b
}

func epDelta(id int, hits uint64) []byte {
	return (&pb{}).varint(1, uint64(id)).varint(3, hits).b
}

type fakeRuntime struct{ flush func() error }

func (f *fakeRuntime) Attach(attach.Sink) error { return nil }
func (f *fakeRuntime) Flush() error {
	if f.flush != nil {
		return f.flush()
	}
	return nil
}

func kitWith(t *testing.T, payloads ...[]byte) *Kit {
	t.Helper()
	k := &Kit{rt: &fakeRuntime{}, m: newModel()}
	feed(t, k, payloads...)
	return k
}

func feed(t *testing.T, k *Kit, payloads ...[]byte) {
	t.Helper()
	for i, p := range payloads {
		path := attach.ManifestPath
		if i%2 == 1 {
			path = attach.DeltaPath
		}
		if err := k.m.accept(path, p); err != nil {
			t.Fatal(err)
		}
	}
}

const (
	shopType = "example.com/shop.Service"
	shopFile = "example.com/shop/shop.go"
)

func shopManifest() []byte {
	return manifest(
		withProbes(
			methodProbe(1, 0, shopType, "Place", site(19, "n <= 0", outcomeMsg(0, 1, 0), outcomeMsg(1, 2, 0), outcomeMsg(2, 2, routineErrorReturn))),
			methodProbe(1, 1, shopType, "Cancel"),
			branchProbe(1, 2, shopType, "Place", 19, 0),
			branchProbe(1, 3, shopType, "Place", 19, 1),
			branchProbe(1, 4, shopType, "Place", 23, 2),
			methodProbe(2, 0, shopFile, "Early"),
			methodProbe(3, 0, "example.com/shop/gen.go", "Gen", generated),
		),
		withSkipped(shopFile, "function native has no Go body"),
		withSkipped("example.com/cgo", "cgo package, not woven"),
		withEndpoint(7, "GET", "/orders/{id}"),
	)
}

func TestAttachFailsWhenTheRuntimeIsAbsent(t *testing.T) {
	k, err := Attach()
	var na *NotAttachedError
	if k != nil || !errors.As(err, &na) || !strings.Contains(na.Reason, "not built with otherlode-go") {
		t.Fatalf("kit %v, error %v", k, err)
	}
	if _, err2 := Attach(); err2 != err {
		t.Errorf("second attach: %v", err2)
	}
	var nilKit *Kit
	if _, err := nilKit.HitCount(shopType, "Place"); !errors.As(err, &na) || !strings.Contains(na.Reason, "not built with otherlode-go") {
		t.Errorf("HitCount on a nil kit: %v", err)
	}
	if err := nilKit.Settle(); !errors.As(err, &na) {
		t.Errorf("Settle on a nil kit: %v", err)
	}
	if _, err := nilKit.CallCount("GET", "/"); !errors.As(err, &na) {
		t.Errorf("CallCount on a nil kit: %v", err)
	}
	if _, err := nilKit.Branches(shopType, "Place"); !errors.As(err, &na) {
		t.Errorf("Branches on a nil kit: %v", err)
	}
}

type recorder struct {
	testing.TB
	failed string
}

func (r *recorder) Helper()                   {}
func (r *recorder) Fatal(args ...interface{}) { r.failed = args[0].(error).Error() }

func TestCurrentFailsTheTestWhenNothingIsAttached(t *testing.T) {
	r := &recorder{}
	if k := Current(r); k != nil || !strings.Contains(r.failed, "not attached") {
		t.Fatalf("kit %v, failure %q", k, r.failed)
	}
}

func TestACountIsTheHighestTotalAndAZeroNeedsADeclaredCountedProbe(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true, delta(1, 0, 5), delta(1, 0, 3), delta(2, 0, 1)))
	for _, w := range []struct {
		class, method string
		want          int64
	}{{shopType, "Place", 5}, {shopType, "Cancel", 0}, {shopFile, "Early", 1}} {
		if got, err := k.HitCount(w.class, w.method); err != nil || got != w.want {
			t.Errorf("HitCount(%s, %s) = %d, %v; want %d", w.class, w.method, got, err, w.want)
		}
	}
	if hit, err := k.WasHit(shopType, "Cancel"); err != nil || hit {
		t.Errorf("WasHit(Cancel) = %v, %v", hit, err)
	}
}

func TestAProbeTheRunNeverDeclaredIsAnUnknownProbeError(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true))
	for _, c := range []struct{ class, method, reason string }{
		{"example.com/shop.Nothing", "Place", "no class"},
		{shopType, "Nope", "Cancel, Place"},
		{"example.com/cgo2", "X", "no class"},
	} {
		_, err := k.HitCount(c.class, c.method)
		var up *UnknownProbeError
		if !errors.As(err, &up) || up.Class != c.class || up.Method != c.method || !strings.Contains(up.Error(), c.reason) {
			t.Errorf("HitCount(%s, %s): %v", c.class, c.method, err)
		}
	}
	if _, err := k.BranchCount(shopType, "Place", 20, RoleThen, ""); !errors.As(err, new(*UnknownProbeError)) {
		t.Errorf("unknown branch line: %v", err)
	}
	if _, err := k.Branches(shopType, "Nope"); !errors.As(err, new(*UnknownProbeError)) {
		t.Errorf("Branches of an unknown method: %v", err)
	}
	if _, err := k.CallCount("GET", "/nope"); !errors.As(err, new(*UnknownEndpointError)) {
		t.Errorf("unknown endpoint: %v", err)
	}
	if _, err := k.CallCount("POST", "/orders/{id}"); !errors.As(err, new(*UnknownEndpointError)) {
		t.Errorf("a route under another verb: %v", err)
	}
}

func TestADeclaredProbeWithoutACountIsANotCountedError(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true, delta(3, 0, 4)))
	for _, c := range []struct {
		name string
		call func() error
		want NotCountedKind
	}{
		{"bodyless function", func() error { _, err := k.HitCount(shopFile, "native"); return err }, NotCountedSkipped},
		{"skipped package type", func() error { _, err := k.HitCount("example.com/cgo.T", "M"); return err }, NotCountedSkipped},
		{"skipped package file", func() error { _, err := k.HitCount("example.com/cgo/x.go", "F"); return err }, NotCountedSkipped},
	} {
		var nc *NotCountedError
		if err := c.call(); !errors.As(err, &nc) || nc.Kind != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if n, err := k.HitCount("example.com/shop/gen.go", "Gen"); err != nil || n != 4 {
		t.Errorf("a generated function: %d, %v", n, err)
	}
	if n, err := k.BranchCount(shopType, "Place", 23, RoleThen, ""); err != nil || n != 0 {
		t.Errorf("a routine outcome: %d, %v", n, err)
	}
	var up *UnknownProbeError
	if _, err := k.HitCount("example.com/cgo/sub.T", "M"); !errors.As(err, &up) {
		t.Errorf("a class in a package nested under a skipped one: %v", err)
	}
}

func TestBranchCountsNameTheOutcomeByLineRoleAndLabel(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true, delta(1, 2, 1), delta(1, 3, 2)))
	if n, err := k.BranchCount(shopType, "Place", 19, RoleElse, ""); err != nil || n != 1 {
		t.Errorf("else = %d, %v", n, err)
	}
	if n, err := k.BranchCount(shopType, "Place", 19, RoleThen, ""); err != nil || n != 2 {
		t.Errorf("then = %d, %v", n, err)
	}
	bs, err := k.Branches(shopType, "Place")
	if err != nil || len(bs) != 3 || bs[0].Condition != "n <= 0" || bs[2].Routine != "error-return" {
		t.Errorf("Branches = %+v, %v", bs, err)
	}
	two := kitWith(t, manifest(withProbes(
		methodProbe(1, 0, shopType, "M", site(5, "x", outcomeMsg(0, 2, 0), outcomeMsg(1, 2, 0))),
		branchProbe(1, 1, shopType, "M", 5, 0), branchProbe(1, 2, shopType, "M", 5, 1))), batch(1, true))
	if _, err := two.BranchCount(shopType, "M", 5, RoleThen, ""); !errors.As(err, new(*AmbiguousProbeError)) {
		t.Errorf("two outcomes alike: %v", err)
	}
}

func TestEndpointsCountPerRouteAndNeverReadAsZeroWhenTheModuleIsOff(t *testing.T) {
	k := kitWith(t, shopManifest(), epBatch(1, epDelta(7, 2)))
	for _, verb := range []string{"GET", "get"} {
		if n, err := k.CallCount(verb, "/orders/{id}"); err != nil || n != 2 {
			t.Errorf("CallCount(%s) = %d, %v", verb, n, err)
		}
	}
	if called, err := k.WasCalled("GET", "/orders/{id}"); err != nil || !called {
		t.Errorf("WasCalled = %v, %v", called, err)
	}
	if eps, err := k.Endpoints(); err != nil || len(eps) != 1 || eps[0].Pattern != "GET /orders/{id}" {
		t.Errorf("Endpoints = %+v, %v", eps, err)
	}
	off := kitWith(t, manifest(withEndpoint(7, "GET", "/orders/{id}"), withDisabled("GODEBUG httpmuxgo121=1")), batch(1, true))
	var nc *NotCountedError
	if _, err := off.CallCount("GET", "/orders/{id}"); !errors.As(err, &nc) || nc.Kind != NotCountedEndpointModuleOff || !strings.Contains(nc.Reason, "httpmuxgo121") {
		t.Errorf("module off: %v", err)
	}
	if _, err := off.CallCount("GET", "/other"); !errors.As(err, &nc) {
		t.Errorf("an undeclared route with the module off: %v", err)
	}
	if mods, err := off.DisabledEndpointModules(); err != nil || len(mods) != 1 {
		t.Errorf("DisabledEndpointModules = %+v, %v", mods, err)
	}
}

func TestAPayloadTheDecoderRefusesFailsEveryQueryAndWait(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true))
	err := k.m.accept(attach.DeltaPath, (&pb{}).varint(99, 1).b)
	var rej *RejectedPayloadError
	if !errors.As(err, &rej) || rej.Path != attach.DeltaPath {
		t.Fatalf("accept: %v", err)
	}
	checks := map[string]func() error{
		"HitCount":       func() error { _, err := k.HitCount(shopType, "Place"); return err },
		"BranchCount":    func() error { _, err := k.BranchCount(shopType, "Place", 19, RoleThen, ""); return err },
		"CallCount":      func() error { _, err := k.CallCount("GET", "/orders/{id}"); return err },
		"Endpoints":      func() error { _, err := k.Endpoints(); return err },
		"SkippedClasses": func() error { _, err := k.SkippedClasses(); return err },
		"Settle":         k.Settle,
		"AwaitProbe":     func() error { return k.AwaitProbe(shopType, "Place", time.Second) },
	}
	for name, call := range checks {
		if err := call(); !errors.As(err, &rej) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSettleFlushesAndRequiresACompleteBatch(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true))
	rt := &fakeRuntime{}
	k.rt = rt
	seq := 1
	rt.flush = func() error {
		seq++
		return k.m.accept(attach.DeltaPath, batch(seq, true, delta(1, 1, uint64(seq))))
	}
	if err := k.Settle(); err != nil {
		t.Fatal(err)
	}
	if n, _ := k.HitCount(shopType, "Cancel"); n != 2 {
		t.Errorf("count after the flush %d", n)
	}
	rt.flush = func() error { seq++; return k.m.accept(attach.DeltaPath, batch(seq, false)) }
	if err := k.Settle(); !errors.As(err, new(*UnsettledError)) {
		t.Errorf("incomplete batch: %v", err)
	}
	rt.flush = func() error { return nil }
	if err := k.Settle(); !errors.As(err, new(*UnsettledError)) {
		t.Errorf("no batch: %v", err)
	}
}

func TestAwaitProbeAndAwaitEndpointFlushUntilTheManifestNamesThem(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true))
	rt := &fakeRuntime{}
	k.rt = rt
	seq, flushes := 1, 0
	rt.flush = func() error {
		seq++
		flushes++
		if flushes == 3 {
			if err := k.m.accept(attach.ManifestPath, manifest(withProbes(methodProbe(4, 0, shopType, "Late")), withEndpoint(8, "POST", "/late"))); err != nil {
				return err
			}
		}
		return k.m.accept(attach.DeltaPath, batch(seq, true))
	}
	if err := k.AwaitProbe(shopType, "Place", time.Second); err != nil || flushes != 0 {
		t.Errorf("a declared probe: %v after %d flushes", err, flushes)
	}
	if err := k.AwaitProbe(shopType, "Late", 5*time.Second); err != nil {
		t.Errorf("late probe: %v", err)
	}
	if err := k.AwaitEndpoint("post", "/late", time.Second); err != nil {
		t.Errorf("late endpoint: %v", err)
	}
	var to *TimeoutError
	if err := k.AwaitProbe(shopType, "Never", 30*time.Millisecond); !errors.As(err, &to) || to.Timeout != 30*time.Millisecond {
		t.Errorf("timeout: %v", err)
	}
	if err := k.AwaitEndpoint("GET", "/never", 30*time.Millisecond); !errors.As(err, &to) {
		t.Errorf("endpoint timeout: %v", err)
	}
}

func TestSkippedClassesAreListedByName(t *testing.T) {
	k := kitWith(t, shopManifest(), batch(1, true))
	got, err := k.SkippedClasses()
	if err != nil || len(got) != 2 || got[0].Class != "example.com/cgo" || got[1].Class != shopFile {
		t.Fatalf("SkippedClasses = %+v, %v", got, err)
	}
}

func TestAFileWhoseOnlyFunctionHasNoBodyStillAnswersUnknownForAnotherName(t *testing.T) {
	k := kitWith(t, manifest(withSkipped("example.com/asm/asm.go", "function native has no Go body")), batch(1, true))
	var nc *NotCountedError
	if _, err := k.HitCount("example.com/asm/asm.go", "native"); !errors.As(err, &nc) {
		t.Errorf("the bodyless function: %v", err)
	}
	if _, err := k.HitCount("example.com/asm/asm.go", "Typo"); !errors.As(err, new(*UnknownProbeError)) {
		t.Errorf("another name: %v", err)
	}
}

func TestBranchValuesAreExportedConstants(t *testing.T) {
	if roleName(roleTaken) != RoleElse || roleName(99) != RoleUnknown {
		t.Errorf("roles %q %q", roleName(roleTaken), roleName(99))
	}
	m := kitWith(t, manifest(withProbes(methodProbe(1, 0, shopType, "M", site(5, "x", outcomeMsg(0, 2, routineErrorReturn), outcomeMsg(1, 2, routineThrowOnly), outcomeMsg(2, 2, 9))),
		branchProbe(1, 1, shopType, "M", 5, 0), branchProbe(1, 2, shopType, "M", 5, 1), branchProbe(1, 3, shopType, "M", 5, 2))), batch(1, true))
	bs, err := m.Branches(shopType, "M")
	if err != nil || len(bs) != 3 || bs[0].Routine != RoutineErrorReturn || bs[1].Routine != RoutineThrowOnly || bs[2].Routine != RoutineUnknown {
		t.Errorf("Branches = %+v, %v", bs, err)
	}
}

func TestCurrentInAFuzzWorkerSaysSoInItsFailure(t *testing.T) {
	attachMu.Lock()
	oldK, oldErr := attached, attachErr
	attached, attachErr = nil, &NotAttachedError{Reason: attach.FuzzWorker}
	attachMu.Unlock()
	defer func() {
		attachMu.Lock()
		attached, attachErr = oldK, oldErr
		attachMu.Unlock()
	}()
	r := &recorder{}
	if Current(r); !strings.Contains(r.failed, "fuzz worker") {
		t.Fatalf("failure %q", r.failed)
	}
}

func TestARouteThatTwoModulesDeclareCountsTheRequestsOfBoth(t *testing.T) {
	for name, hits := range map[string][2]uint64{"first only": {3, 0}, "second only": {0, 3}, "both": {1, 2}} {
		k := kitWith(t, manifest(withEndpoint(2, "GET", "/a"), withEndpoint(8194, "GET", "/a"), withEndpoint(3, "GET", "/b")),
			epBatch(1, epDelta(2, hits[0]), epDelta(8194, hits[1])))
		for range 50 {
			n, err := k.CallCount("GET", "/a")
			called, cerr := k.WasCalled("GET", "/a")
			if err != nil || cerr != nil || n != 3 || !called {
				t.Fatalf("%s: CallCount %d, %v; WasCalled %v, %v", name, n, err, called, cerr)
			}
		}
	}
}

func TestEndpointsOfOneRouteKeepOneOrder(t *testing.T) {
	const n = 40
	routes := []string{"/c", "/a", "/b"}
	var all []func(*pb)
	for id := range n {
		all = append(all, func(w *pb) {
			w.bytes(6, (&pb{}).varint(1, uint64(id*8192+1)).str(2, "GET").str(3, routes[id%3]).str(11, strconv.Itoa(id)).b)
		})
	}
	k := kitWith(t, manifest(all...))
	for range 50 {
		got, err := k.Endpoints()
		if err != nil || len(got) != n {
			t.Fatalf("Endpoints %+v, %v", got, err)
		}
		last := map[string]int{}
		for _, e := range got {
			id, err := strconv.Atoi(e.Registrant)
			if err != nil {
				t.Fatal(err)
			}
			if before, ok := last[e.Route]; ok && id < before {
				t.Fatalf("%s lists %d after %d", e.Route, id, before)
			}
			last[e.Route] = id
		}
	}
}
