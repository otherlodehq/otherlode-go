package seam

import (
	"fmt"
	"sync"
	"testing"
)

func TestIdentityNormalisesPatterns(t *testing.T) {
	for _, c := range []struct{ pattern, verb, route string }{
		{"/a", "*", "/a"},
		{"/a/", "*", "/a/*"},
		{"/", "*", "/*"},
		{"/{$}", "*", "/"},
		{"/a/{$}", "*", "/a"},
		{"/a/{id}", "*", "/a/{id}"},
		{"/a/{id}/b", "*", "/a/{id}/b"},
		{"/a/{rest...}", "*", "/a/*"},
		{"/{rest...}", "*", "/*"},
		{"/a/{id}/", "*", "/a/{id}/*"},
		{"GET /a", "GET", "/a"},
		{"POST /a/{$}", "POST", "/a"},
		{"GET   /a/", "GET", "/a/*"},
		{"GET\t/a", "GET", "/a"},
		{"example.com/a", "*", "/a"},
		{"example.com/", "*", "/*"},
		{"GET example.com:8080/a/{x}", "GET", "/a/{x}"},
		{"/a//b", "*", "/a/b"},
		{"/Orders", "*", "/Orders"},
		{"/files/*", "*", "/files/*"},
		{"/{{x}}", "*", "/{{x}}"},
		{"/a/b.txt", "*", "/a/b.txt"},
	} {
		verb, route := otherlodeIdentity(c.pattern)
		if verb != c.verb || route != c.route {
			t.Errorf("%q: got %s %s, want %s %s", c.pattern, verb, route, c.verb, c.route)
		}
	}
}

func TestMergedPatternsShareOneSlot(t *testing.T) {
	var tab otherlodeTable
	a := tab.add(rec("/a"))
	b := tab.add(rec("/a/{$}"))
	c := tab.add(rec("example.com/a"))
	d := tab.add(rec("GET /a"))
	e := tab.add(rec("/a/"))
	if a == 0 || a != b || a != c || a == d || a == e || d == e {
		t.Fatalf("slots %d %d %d %d %d", a, b, c, d, e)
	}
	if tab.add(rec("/a")) != a {
		t.Fatal("a repeated pattern got a new slot")
	}
}

func rec(pattern string) otherlodeRecord {
	v, r := otherlodeIdentity(pattern)
	return otherlodeRecord{verb: v, route: r, pattern: pattern, handlerKind: 1, handler: "h", handlerFile: "h.go", registrant: "main.main", registrantFile: "main.go"}
}

func TestRepeatedRegistrationsKeepOneRecord(t *testing.T) {
	var tab otherlodeTable
	for range 1000 {
		tab.add(rec("/a"))
		tab.add(rec("POST /b"))
	}
	recs, state, _ := tab.read(0)
	if len(recs) != 2 || state != 0 {
		t.Fatalf("%d records, state %d", len(recs), state)
	}
}

func TestADifferentHandlerOrRegistrantAddsARecord(t *testing.T) {
	var tab otherlodeTable
	r := rec("/a")
	tab.add(r)
	r.handler = "other"
	tab.add(r)
	r.registrant = "lib.Register"
	tab.add(r)
	recs, _, _ := tab.read(0)
	if len(recs) != 3 || recs[0].slot != recs[2].slot {
		t.Fatalf("records %+v", recs)
	}
	more, _, _ := tab.read(2)
	if len(more) != 1 || more[0].registrant != "lib.Register" {
		t.Fatalf("read from 2: %+v", more)
	}
}

func TestManyAnswersForOneSlotEndWithAMarker(t *testing.T) {
	var tab otherlodeTable
	for i := range 3 * otherlodeMaxAnswers {
		r := rec("/a")
		r.handler = fmt.Sprint("h", i)
		r.handlerFile = fmt.Sprint("h", i, ".go")
		tab.add(r)
	}
	recs, state, _ := tab.read(0)
	if state != 0 || len(recs) != otherlodeMaxAnswers+1 || recs[len(recs)-1].handlerKind != -1 {
		t.Fatalf("%d records, state %d, last %+v", len(recs), state, recs[len(recs)-1])
	}
}

func TestRunningOutOfSlotsSwitchesTheTableOff(t *testing.T) {
	var tab otherlodeTable
	for i := 1; i < otherlodeSlots; i++ {
		if s := tab.add(rec(fmt.Sprintf("/r%d", i))); s != int32(i) {
			t.Fatalf("route %d got slot %d", i, s)
		}
	}
	if tab.add(rec("/r1")) != 1 {
		t.Fatal("a known route lost its slot")
	}
	if s := tab.add(rec("/one-too-many")); s != 0 {
		t.Fatalf("overflow got slot %d", s)
	}
	n, state, detail := len(tab.recs), 0, ""
	_, state, detail = tab.read(0)
	if state != 1 || detail != "* /one-too-many" {
		t.Fatalf("state %d detail %q", state, detail)
	}
	if tab.add(rec("/r1")) != 0 || len(tab.recs) != n {
		t.Fatal("a switched-off table kept registering")
	}
}

func TestAFailureSwitchesTheTableOff(t *testing.T) {
	var tab otherlodeTable
	tab.add(rec("/a"))
	tab.fail("boom")
	tab.fail("second")
	_, state, detail := tab.read(0)
	if state != 3 || detail != "boom" || tab.add(rec("/b")) != 0 {
		t.Fatalf("state %d detail %q", state, detail)
	}
}

func TestConcurrentRegistrationsAgree(t *testing.T) {
	var tab otherlodeTable
	var wg sync.WaitGroup
	slots := make([][]int32, 8)
	for g := range slots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 200 {
				slots[g] = append(slots[g], tab.add(rec(fmt.Sprintf("/c%d", i))))
			}
		}()
	}
	wg.Wait()
	for g := 1; g < len(slots); g++ {
		for i := range slots[g] {
			if slots[g][i] != slots[0][i] || slots[0][i] == 0 {
				t.Fatalf("goroutine %d route %d got slot %d, goroutine 0 got %d", g, i, slots[g][i], slots[0][i])
			}
		}
	}
}

func TestRegistrantsOfOnePackageAreOneAnswer(t *testing.T) {
	var tab otherlodeTable
	for i := range 3 * otherlodeMaxAnswers {
		r := rec("/a")
		r.registrant = "example.com/app.r" + string(rune('a'+i))
		r.registrantFile = "/src/app/r" + string(rune('a'+i)) + ".go"
		tab.add(r)
	}
	recs, _, _ := tab.read(0)
	for _, r := range recs {
		if r.handlerKind == -1 {
			t.Fatalf("a marker ended %d records", len(recs))
		}
	}
	r := rec("/a")
	r.registrant = "example.com/lib.Register"
	tab.add(r)
	if more, _, _ := tab.read(0); len(more) != len(recs)+1 {
		t.Fatalf("records %+v", more)
	}
}

func TestRegistrantPackageIsCutFromTheFunctionName(t *testing.T) {
	for fn, want := range map[string]string{
		"main.main":                   "main",
		"example.com/app.r1":          "example.com/app",
		"example.com/app.(*T).M":      "example.com/app",
		"example.com/a.b.c/lib.Reg":   "example.com/a.b.c/lib",
		"gopkg.in/yaml%2ev3.Register": "gopkg.in/yaml%2ev3",
		"example.com/app.F[...]":      "example.com/app",
		"":                            "",
	} {
		if got := otherlodePackageOf(fn); got != want {
			t.Errorf("%q: %q, want %q", fn, got, want)
		}
	}
}

func TestOneFactoryInlinedIntoManyCallersIsOneAnswer(t *testing.T) {
	var tab otherlodeTable
	for i := range 3 * otherlodeMaxAnswers {
		r := rec("/a")
		r.handler = fmt.Sprint("main.caller", i, ".factory.func1")
		r.handlerFile = "/src/app/names.go"
		tab.add(r)
	}
	recs, _, _ := tab.read(0)
	for _, r := range recs {
		if r.handlerKind == -1 {
			t.Fatalf("a marker ended %d records", len(recs))
		}
	}
	if len(recs) != 3*otherlodeMaxAnswers {
		t.Fatalf("%d records", len(recs))
	}
}

func TestNamesOfOneAnswerAreBounded(t *testing.T) {
	var tab otherlodeTable
	for i := range 10 * otherlodeMaxNames {
		r := rec("/a")
		r.handler = fmt.Sprint("main.caller", i, ".factory.func1")
		tab.add(r)
	}
	recs, _, _ := tab.read(0)
	if len(recs) != otherlodeMaxNames+1 || recs[len(recs)-1].handlerKind != -1 {
		t.Fatalf("%d records", len(recs))
	}
}

func TestRegistrantsInDifferentFilesOfOneNameAreTwoAnswers(t *testing.T) {
	var tab otherlodeTable
	a := rec("/a")
	a.registrant, a.registrantFile = "main.main", "/src/app/main.go"
	b := rec("/a")
	b.registrant, b.registrantFile = "main.main.Registerer.func1", "/src/lib/lib.go"
	tab.add(a)
	tab.add(b)
	if recs, _, _ := tab.read(0); len(recs) != 2 {
		t.Fatalf("records %+v", recs)
	}
}

func TestAssigningASlotPublishesNothing(t *testing.T) {
	var tab otherlodeTable
	s := tab.assign("GET /a", 2)
	if s != 2 || tab.assign("GET /a", 2) != 2 || tab.assign("GET /b", 2) != 3 {
		t.Fatalf("slots %d", s)
	}
	if recs, _, _ := tab.read(0); len(recs) != 0 {
		t.Fatalf("records %+v", recs)
	}
	r := rec("/a")
	tab.publish(s, r)
	tab.publish(s, r)
	recs, _, _ := tab.read(0)
	if len(recs) != 1 || recs[0].slot != 2 {
		t.Fatalf("records %+v", recs)
	}
}

func TestAReservedSlotIsNeverAssigned(t *testing.T) {
	var tab otherlodeTable
	for i := 2; i < otherlodeSlots; i++ {
		if s := tab.assign(fmt.Sprintf("GET /r%d", i), 2); s != int32(i) {
			t.Fatalf("route %d got slot %d", i, s)
		}
	}
	if s := tab.assign("GET /one-too-many", 2); s != 0 {
		t.Fatalf("overflow got slot %d", s)
	}
	if _, state, detail := tab.read(0); state != 1 || detail != "GET /one-too-many" {
		t.Fatalf("state %d detail %q", state, detail)
	}
}

func TestPublishingToSlotZeroDoesNothing(t *testing.T) {
	var tab otherlodeTable
	tab.publish(0, rec("/a"))
	if recs, _, _ := tab.read(0); len(recs) != 0 {
		t.Fatalf("records %+v", recs)
	}
}
