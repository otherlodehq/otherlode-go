package shop_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"example.com/testkit/shop"
	"go.otherlode.dev/go/otherlodetest"
)

const (
	svc  = "example.com/testkit/shop.Service"
	file = "example.com/testkit/shop/shop.go"
)

func TestMain(m *testing.M) {
	shop.Early(3)
	if os.Getenv("TK_LATE") == "" {
		otherlodetest.Main(m)
		return
	}
	time.Sleep(3 * time.Second)
	fmt.Println("TK-BEFORE-ATTACH")
	_, err := otherlodetest.Attach()
	time.Sleep(300 * time.Millisecond)
	fmt.Println("TK-ATTACHED", err)
	code := m.Run()
	time.Sleep(2500 * time.Millisecond)
	os.Exit(code)
}

func only(t *testing.T, name string) {
	t.Helper()
	if os.Getenv("TK_CASE") != name {
		t.Skip("set TK_CASE=" + name)
	}
}

func settled(t *testing.T) *otherlodetest.Kit {
	t.Helper()
	k := otherlodetest.Current(t)
	if err := k.Settle(); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestMethodAndBranchCounts(t *testing.T) {
	s := shop.New()
	s.Place("apple", 1)
	s.Place("apple", 0)
	s.Place("pear", 1)
	for _, n := range []int{5, 50, 7, 500} {
		shop.Size(n)
	}
	shop.Sum([]int{1, 2, 3})
	k := settled(t)

	for _, w := range []struct {
		class, method string
		want          int64
	}{{svc, "Place", 3}, {svc, "lookup", 2}, {svc, "Unused", 0}, {file, "Size", 4}, {file, "Sum", 1}, {file, "New", 1}, {file, "Early", 1}} {
		got, err := k.HitCount(w.class, w.method)
		if err != nil || got != w.want {
			t.Errorf("HitCount(%s, %s) = %d, %v; want %d", w.class, w.method, got, err, w.want)
		}
	}
	if hit, err := k.WasHit(svc, "Unused"); err != nil || hit {
		t.Errorf("WasHit(Unused) = %v, %v", hit, err)
	}
	if hit, err := k.WasHit(svc, "Place"); err != nil || !hit {
		t.Errorf("WasHit(Place) = %v, %v", hit, err)
	}
	for _, w := range []struct {
		class, method string
		line          int
		role          otherlodetest.Role
		label         string
		want          int64
	}{
		{svc, "Place", 19, otherlodetest.RoleThen, "", 1},
		{svc, "Place", 19, otherlodetest.RoleElse, "", 2},
		{svc, "lookup", 32, otherlodetest.RoleThen, "", 1},
		{svc, "lookup", 32, otherlodetest.RoleElse, "", 1},
		{file, "Size", 48, otherlodetest.RoleCase, "n < 10", 2},
		{file, "Size", 48, otherlodetest.RoleCase, "n < 100", 1},
		{file, "Size", 48, otherlodetest.RoleDefault, "", 1},
		{file, "Sum", 60, otherlodetest.RoleLoop, "", 3},
		{file, "Early", 39, otherlodetest.RoleThen, "", 1},
		{file, "Early", 39, otherlodetest.RoleElse, "", 0},
	} {
		got, err := k.BranchCount(w.class, w.method, w.line, w.role, w.label)
		if err != nil || got != w.want {
			t.Errorf("BranchCount(%s, %s, %d, %s, %q) = %d, %v; want %d", w.class, w.method, w.line, w.role, w.label, got, err, w.want)
		}
	}
	bs, err := k.Branches(svc, "Place")
	if err != nil || len(bs) != 4 || bs[0].Line != 19 || bs[0].Condition != "n <= 0" {
		t.Errorf("Branches(Place) = %+v, %v", bs, err)
	}
}

func TestEndpointCounts(t *testing.T) {
	h := shop.New().Handler()
	for _, target := range []string{"/orders/1", "/orders/2", "/health"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}
	k := settled(t)
	for _, w := range []struct {
		verb, route string
		want        int64
	}{{"GET", "/orders/{id}", 2}, {"POST", "/orders", 0}, {"*", "/health", 1}, {"get", "/orders/{id}", 2}, {"", "/health", 1}} {
		got, err := k.CallCount(w.verb, w.route)
		if err != nil || got != w.want {
			t.Errorf("CallCount(%q, %q) = %d, %v; want %d", w.verb, w.route, got, err, w.want)
		}
	}
	if called, err := k.WasCalled("POST", "/orders"); err != nil || called {
		t.Errorf("WasCalled(POST /orders) = %v, %v", called, err)
	}
	if err := k.AwaitEndpoint("GET", "/orders/{id}", time.Second); err != nil {
		t.Error(err)
	}
	if err := k.AwaitProbe(svc, "Place", time.Second); err != nil {
		t.Error(err)
	}
}

func TestUndeclaredProbesAreErrors(t *testing.T) {
	k := settled(t)
	var up *otherlodetest.UnknownProbeError
	if _, err := k.HitCount(svc, "NoSuchMethod"); !errors.As(err, &up) {
		t.Errorf("unknown method: %v", err)
	}
	if _, err := k.HitCount("example.com/testkit/shop.Nothing", "Place"); !errors.As(err, &up) {
		t.Errorf("unknown class: %v", err)
	}
	if _, err := k.BranchCount(svc, "Place", 18, otherlodetest.RoleThen, ""); !errors.As(err, &up) {
		t.Errorf("unknown branch: %v", err)
	}
	var ue *otherlodetest.UnknownEndpointError
	if _, err := k.CallCount("GET", "/nope"); !errors.As(err, &ue) {
		t.Errorf("unknown endpoint: %v", err)
	}
	var to *otherlodetest.TimeoutError
	if err := k.AwaitProbe(svc, "NoSuchMethod", 50*time.Millisecond); !errors.As(err, &to) {
		t.Errorf("await: %v", err)
	}
}

func TestDeclaredButNotCountedProbesAreErrors(t *testing.T) {
	k := settled(t)
	var nc *otherlodetest.NotCountedError
	if _, err := k.BranchCount(svc, "Place", 23, otherlodetest.RoleThen, ""); !errors.As(err, &nc) || nc.Kind != otherlodetest.NotCountedRoutine {
		t.Errorf("routine outcome: %v", err)
	}
	if _, err := k.HitCount("example.com/testkit/shop/gen.go", "Generated"); !errors.As(err, &nc) || nc.Kind != otherlodetest.NotCountedGenerated {
		t.Errorf("generated function: %v", err)
	}
	if _, err := k.HitCount(file, "native"); !errors.As(err, &nc) || nc.Kind != otherlodetest.NotCountedSkipped {
		t.Errorf("bodyless function: %v", err)
	}
	skipped, err := k.SkippedClasses()
	if err != nil || len(skipped) != 1 || skipped[0].Class != file {
		t.Errorf("SkippedClasses = %+v, %v", skipped, err)
	}
}

func TestEndpointCountsFailWhenTheModuleIsOff(t *testing.T) {
	only(t, "httpoff")
	shop.New().Handler()
	k := settled(t)
	var nc *otherlodetest.NotCountedError
	if _, err := k.CallCount("GET", "/orders/{id}"); !errors.As(err, &nc) || nc.Kind != otherlodetest.NotCountedEndpointModuleOff {
		t.Errorf("CallCount: %v", err)
	}
	if mods, err := k.DisabledEndpointModules(); err != nil || len(mods) != 1 || mods[0].Module != "net-http" {
		t.Errorf("DisabledEndpointModules = %+v, %v", mods, err)
	}
}
