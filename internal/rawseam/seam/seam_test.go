package seam

import (
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"unsafe"
)

func hello(http.ResponseWriter, *http.Request) {}

type ptrH struct{ n int }

func (*ptrH) ServeHTTP(http.ResponseWriter, *http.Request) {}

type valH struct{ a, b, c, d, e int }

func (valH) ServeHTTP(http.ResponseWriter, *http.Request) {}

type funcH func(http.ResponseWriter, *http.Request)

func (funcH) ServeHTTP(http.ResponseWriter, *http.Request) {}

func typeWord(v any) unsafe.Pointer { return (*[2]unsafe.Pointer)(unsafe.Pointer(&v))[0] }

func TestAHandlerFuncGivesItsEntryPC(t *testing.T) {
	closure := func(http.ResponseWriter, *http.Request) {}
	for name, f := range map[string]http.HandlerFunc{"func": hello, "closure": closure, "method value": new(ptrH).ServeHTTP} {
		pc, typ := otherlodeWords(f)
		if pc == 0 || typ != nil || pc != reflect.ValueOf(f).Pointer() {
			t.Errorf("%s: pc %#x, type word %p", name, pc, typ)
		}
	}
}

func TestOtherHandlersGiveTheirTypeWord(t *testing.T) {
	for name, h := range map[string]http.Handler{
		"pointer":         &ptrH{},
		"struct":          valH{},
		"named func type": funcH(hello),
		"nil pointer":     (*ptrH)(nil),
		"file server":     http.FileServer(http.Dir(".")),
	} {
		pc, typ := otherlodeWords(h)
		if pc != 0 || typ == nil || typ != typeWord(h) {
			t.Errorf("%s: pc %#x, type word %p, want %p", name, pc, typ, typeWord(h))
		}
	}
}

func TestANilHandlerGivesNoWords(t *testing.T) {
	for name, h := range map[string]http.Handler{"nil func": http.HandlerFunc(nil), "nil interface": nil} {
		if pc, typ := otherlodeWords(h); pc != 0 || typ != nil {
			t.Errorf("%s: pc %#x, type word %p", name, pc, typ)
		}
	}
}

func rec(verb, route string) otherlodeRecord {
	pc, typ := otherlodeWords(http.HandlerFunc(hello))
	return otherlodeRecord{verb: verb, route: route, pattern: route, pc: pc, typ: typ}
}

func ptrRec(verb, route string, h http.Handler) otherlodeRecord {
	r := rec(verb, route)
	r.pc, r.typ = otherlodeWords(h)
	return r
}

func TestSlotsFollowIdentityAndStartAfterTheReservedOnes(t *testing.T) {
	var tab otherlodeTable
	a := tab.add(rec("GET", "/a"))
	b := tab.add(rec("POST", "/a"))
	c := tab.add(rec("GET", "/b"))
	if a != 2 || b != 3 || c != 4 {
		t.Fatalf("slots %d %d %d", a, b, c)
	}
	if tab.add(rec("GET", "/a")) != a || tab.assign("POST", "/a") != b {
		t.Fatal("a known identity changed slot")
	}
	for _, r := range func() []otherlodeRecord { r, _, _ := tab.read(0); return r }() {
		if r.slot < 2 {
			t.Fatalf("record on slot %d", r.slot)
		}
	}
}

func TestEqualWordsAreOneAnswerAndDifferentWordsAreTwo(t *testing.T) {
	var tab otherlodeTable
	tab.add(rec("GET", "/a"))
	tab.add(rec("GET", "/a"))
	tab.add(ptrRec("GET", "/a", &ptrH{}))
	tab.add(ptrRec("GET", "/a", &ptrH{n: 1}))
	tab.add(ptrRec("GET", "/a", valH{}))
	tab.add(ptrRec("GET", "/a", http.HandlerFunc(nil)))
	tab.add(ptrRec("GET", "/a", nil))
	recs, state, _ := tab.read(0)
	if state != 0 || len(recs) != 4 {
		t.Fatalf("state %d, records %+v", state, recs)
	}
}

func TestManyAnswersForOneSlotEndWithAMarker(t *testing.T) {
	var tab otherlodeTable
	for i := range 3 * otherlodeMaxAnswers {
		r := rec("GET", "/a")
		r.pc += uintptr(i)
		tab.add(r)
	}
	recs, state, _ := tab.read(0)
	last := recs[len(recs)-1]
	if state != 0 || len(recs) != otherlodeMaxAnswers+1 || !last.capped || last.pc != 0 || last.typ != nil || last.slot != 2 {
		t.Fatalf("%d records, state %d, last %+v", len(recs), state, last)
	}
	for _, r := range recs[:len(recs)-1] {
		if r.capped {
			t.Fatalf("early marker in %+v", recs)
		}
	}
}

func TestAnswersOfOneSlotDoNotCountAgainstAnother(t *testing.T) {
	var tab otherlodeTable
	for i := range 2 * otherlodeMaxAnswers {
		for _, route := range []string{"/a", "/b"} {
			r := rec("GET", route)
			r.pc += uintptr(i)
			tab.add(r)
		}
	}
	recs, _, _ := tab.read(0)
	if len(recs) != 2*(otherlodeMaxAnswers+1) {
		t.Fatalf("%d records", len(recs))
	}
}

func TestRunningOutOfSlotsSwitchesTheTableOff(t *testing.T) {
	var tab otherlodeTable
	for i := otherlodeFirstSlot; i < otherlodeSlots; i++ {
		if s := tab.add(rec("GET", fmt.Sprintf("/r%d", i))); s != int32(i) {
			t.Fatalf("route %d got slot %d", i, s)
		}
	}
	if tab.add(rec("GET", "/r2")) != 2 {
		t.Fatal("a known route lost its slot")
	}
	if s := tab.add(rec("GET", "/one-too-many")); s != 0 {
		t.Fatalf("overflow got slot %d", s)
	}
	n := len(tab.recs)
	_, state, detail := tab.read(0)
	if state != 1 || detail != "GET /one-too-many" {
		t.Fatalf("state %d detail %q", state, detail)
	}
	if tab.add(rec("GET", "/r2")) != 0 || len(tab.recs) != n {
		t.Fatal("a switched-off table kept registering")
	}
}

func TestAFailureSwitchesTheTableOff(t *testing.T) {
	var tab otherlodeTable
	tab.add(rec("GET", "/a"))
	tab.fail("boom")
	tab.fail("second")
	_, state, detail := tab.read(0)
	if state != 3 || detail != "boom" || tab.add(rec("GET", "/b")) != 0 {
		t.Fatalf("state %d detail %q", state, detail)
	}
}

func TestARefusalSwitchesTheTableOffAndKeepsTheFirstReason(t *testing.T) {
	var tab otherlodeTable
	tab.add(rec("GET", "/a"))
	tab.refuse("/x/*")
	tab.refuse("/y/*")
	tab.fail("boom")
	_, state, detail := tab.read(0)
	if state != 5 || detail != "/x/*" || tab.add(rec("GET", "/b")) != 0 {
		t.Fatalf("state %d detail %q", state, detail)
	}
}

func TestReadReturnsRecordsFromAnIndexInOrder(t *testing.T) {
	var tab otherlodeTable
	for i := range 5 {
		tab.add(rec("GET", fmt.Sprint("/r", i)))
	}
	all, _, _ := tab.read(0)
	from3, _, _ := tab.read(3)
	none, _, _ := tab.read(99)
	if len(all) != 5 || len(from3) != 2 || len(none) != 0 {
		t.Fatalf("%d %d %d records", len(all), len(from3), len(none))
	}
	for i, r := range all {
		if r.route != fmt.Sprint("/r", i) || r.slot != i+2 {
			t.Fatalf("record %d: %+v", i, r)
		}
	}
	if from3[0] != all[3] || from3[1] != all[4] {
		t.Fatalf("read from 3: %+v", from3)
	}
}

func TestTheReservedSlotsPublishNothing(t *testing.T) {
	var tab otherlodeTable
	tab.publish(1, rec("GET", "/a"))
	tab.assign("GET", "/a")
	tab.publish(1, rec("GET", "/b"))
	tab.publish(0, rec("GET", "/b"))
	if recs, _, _ := tab.read(0); len(recs) != 0 {
		t.Fatalf("records %+v", recs)
	}
}

func TestAssigningASlotPublishesNothingUntilAnAnswerComes(t *testing.T) {
	var tab otherlodeTable
	s := tab.assign("GET", "/a")
	if s != 2 {
		t.Fatalf("slot %d", s)
	}
	if recs, _, _ := tab.read(0); len(recs) != 0 {
		t.Fatalf("records %+v", recs)
	}
	tab.publish(s, rec("GET", "/a"))
	tab.publish(0, rec("GET", "/a"))
	if recs, _, _ := tab.read(0); len(recs) != 1 || recs[0].slot != 2 {
		t.Fatalf("records %+v", recs)
	}
}

func TestConcurrentAddsAndReadsAgree(t *testing.T) {
	var tab otherlodeTable
	var wg sync.WaitGroup
	slots := make([][]int32, 8)
	for g := range slots {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for i := range 200 {
				slots[g] = append(slots[g], tab.add(rec("GET", fmt.Sprintf("/c%d", i))))
			}
		}()
		go func() {
			defer wg.Done()
			from := 0
			for range 200 {
				recs, _, _ := tab.read(from)
				from += len(recs)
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
	if recs, _, _ := tab.read(0); len(recs) != 200 {
		t.Fatalf("%d records", len(recs))
	}
}

func TestARefusalWithAStateKeepsTheFirstStateAndDetail(t *testing.T) {
	var tab otherlodeTable
	tab.add(rec("GET", "/a"))
	tab.refuseAs(6, "/x/*")
	tab.refuseAs(7, "/y/*")
	tab.refuse("/z/*")
	_, state, detail := tab.read(0)
	if state != 6 || detail != "/x/*" || tab.add(rec("GET", "/b")) != 0 {
		t.Fatalf("state %d detail %q", state, detail)
	}
}

func TestTheLockedCallsRunUnderTheCallersLock(t *testing.T) {
	var tab otherlodeTable
	otherlodeTake()
	s := tab.assignLocked("GET", "/a")
	tab.publishLocked(s, rec("GET", "/a"))
	tab.failLocked("boom")
	tab.failLocked("second")
	otherlodeRelease()
	recs, state, detail := tab.read(0)
	if s != 2 || len(recs) != 1 || state != 3 || detail != "boom" {
		t.Fatalf("slot %d, records %+v, state %d detail %q", s, recs, state, detail)
	}
	var other otherlodeTable
	otherlodeTake()
	other.refuseLocked(7, "/m/*")
	other.refuseLocked(6, "/n/*")
	otherlodeRelease()
	if _, state, detail := other.read(0); state != 7 || detail != "/m/*" {
		t.Fatalf("state %d detail %q", state, detail)
	}
}
