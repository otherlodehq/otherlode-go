package manifest

import (
	"reflect"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := &Package{
		Path:     "example.com/shop/orders",
		Name:     "orders",
		Counters: 9,
		Classes: []Class{
			{
				Name:       "example.com/shop/orders.Service",
				SourceFile: "service.go",
				Kind:       KindType,
				Packages:   []GoPackage{{Path: "example.com/shop/orders", Name: "orders"}, {Path: "gopkg.in/yaml.v3", Name: "yaml"}},
				References: []string{"github.com/jackc/pgx/v5"},
				Probes: []Probe{
					{Counter: 0, Method: "Place", Descriptor: "func(context.Context, string) error", Line: 12, ParamNames: []string{"ctx", "id"}, References: []string{"gopkg.in/yaml.v3", "k8s.io/api"}, Sites: []Site{
						{Index: 0, Line: 13, Key: "00112233445566778899aabbccddeeff", Guard: -1, Condition: []Part{{PartCode, "err != "}, {PartStringLiteral, "x"}, {PartPlaceholder, ""}}, Outcomes: []Outcome{
							{Counter: 3, Branch: 0, Role: RoleFallThrough, Key: "ffeeddccbbaa99887766554433221100", Routine: RoutineThrowOnly, Guarded: []LineRange{{File: "service.go", First: 14, Last: 15}}, Partly: []LineRange{{File: "service.go", First: 17, Last: 17}}},
							{Counter: 4, Branch: 1, Role: RoleTaken},
						}},
						{Index: 1, Line: 20, Guard: 1, Outcomes: []Outcome{
							{Counter: 5, Branch: 2, Role: RoleCase, Label: []Part{{PartCode, "1, 2"}}},
							{Counter: 6, Branch: 3, Role: RoleDefault},
							{Counter: 7, Branch: 4, Role: RoleLoopBody},
						}},
					}},
					{Counter: 2, Method: "Place.func1", Descriptor: "func()", Line: 14, Lambda: true},
				},
			},
			{
				Name:       "example.com/shop/orders/place.go",
				SourceFile: "place.go",
				Kind:       KindFile,
				Probes:     []Probe{{Counter: 1, Method: "helper", Descriptor: "func(...int) (int, error)", Line: 3, Static: true, Generated: true, ParamNames: []string{"", "_"}}},
			},
		},
		Skipped: []Skipped{{Class: "example.com/shop/orders/asm.go", Reason: "assembly body: add"}},
	}
	got, err := Decode(Encode(p))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, p)
	}
}

func TestSkippedPackageRoundTrip(t *testing.T) {
	p := &Package{Path: "example.com/cgo", Skip: "cgo package"}
	got, err := Decode(Encode(p))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("got %+v", got)
	}
}

func TestDecodeRejectsDamage(t *testing.T) {
	s := Encode(&Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Method: "M"}}}}})
	for i := 0; i < len(s); i++ {
		if _, err := Decode(s[:i]); err == nil {
			t.Fatalf("truncated at %d of %d: no error", i, len(s))
		}
	}
	if _, err := Decode(s + "x"); err == nil {
		t.Fatal("trailing byte: no error")
	}
	if _, err := Decode(""); err == nil {
		t.Fatal("empty: no error")
	}
}

func TestDecodeRejectsCounterOutOfRange(t *testing.T) {
	s := Encode(&Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Counter: 1, Method: "M"}}}}})
	if _, err := Decode(s); err == nil {
		t.Fatal("counter 1 of 1: no error")
	}
}

func TestDecodeRejectsHugeNumbers(t *testing.T) {
	if _, err := Decode("\x07\x80\x80\x80\x80\x08"); err == nil {
		t.Fatal("2^31 length accepted")
	}
	if _, err := Decode("\x07\x00\x00\x00\x80\x80\x80\x80\x08\x00\x00"); err == nil {
		t.Fatal("2^31 counters accepted")
	}
}

func TestDecodeRejectsOtherVersions(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Method: "M"}}}}}))
	if _, err := Decode(string(b)); err != nil {
		t.Fatal(err)
	}
	b[0] = 1
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 1: no error")
	}
}

func TestDecodeRejectsAClassWithoutAKnownKind(t *testing.T) {
	for _, k := range []Kind{0, 3} {
		s := Encode(&Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: k, Probes: []Probe{{Method: "M"}}}}})
		if _, err := Decode(s); err == nil {
			t.Errorf("kind %d: no error", k)
		}
	}
}

func withSites(mutate func(*Package)) string {
	p := &Package{Path: "a", Name: "a", Counters: 4, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Counter: 0, Method: "M", Sites: []Site{
		{Index: 0, Line: 3, Guard: -1, Outcomes: []Outcome{{Counter: 1, Branch: 0, Role: RoleFallThrough}, {Counter: 2, Branch: 1, Role: RoleTaken}}},
		{Index: 1, Line: 4, Guard: 0, Outcomes: []Outcome{{Counter: 3, Branch: 2, Role: RoleLoopBody}}},
	}}}}}}
	mutate(p)
	return Encode(p)
}

func TestDecodeRejectsTruncatedSites(t *testing.T) {
	s := withSites(func(*Package) {})
	if _, err := Decode(s); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(s); i++ {
		if _, err := Decode(s[:i]); err == nil {
			t.Fatalf("truncated at %d of %d: no error", i, len(s))
		}
	}
}

func TestDecodeRejectsAnUnknownRole(t *testing.T) {
	for _, r := range []Role{0, 6, 200} {
		s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Outcomes[0].Role = r })
		if _, err := Decode(s); err == nil {
			t.Errorf("role %d: no error", r)
		}
	}
}

func TestDecodeRejectsAnUnknownRoutine(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Outcomes[0].Routine = 3 })
	if _, err := Decode(s); err == nil {
		t.Fatal("routine 3: no error")
	}
}

func TestDecodeRejectsAnUnknownPartKind(t *testing.T) {
	for _, k := range []PartKind{0, 4} {
		s := withSites(func(p *Package) {
			p.Classes[0].Probes[0].Sites[0].Condition = []Part{{Kind: k, Text: "x"}}
		})
		if _, err := Decode(s); err == nil {
			t.Errorf("condition part kind %d: no error", k)
		}
		s = withSites(func(p *Package) {
			p.Classes[0].Probes[0].Sites[0].Outcomes[0].Label = []Part{{Kind: k, Text: "x"}}
		})
		if _, err := Decode(s); err == nil {
			t.Errorf("label part kind %d: no error", k)
		}
	}
}

func TestDecodeRejectsAnOutcomeCounterOutOfRange(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Outcomes[1].Counter = 4 })
	if _, err := Decode(s); err == nil {
		t.Fatal("counter 4 of 4: no error")
	}
}

func TestDecodeRejectsARepeatedBranchIndex(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[1].Outcomes[0].Branch = 1 })
	if _, err := Decode(s); err == nil {
		t.Fatal("branch 1 twice in a class: no error")
	}
	s = withSites(func(p *Package) {
		p.Classes = append(p.Classes, Class{Name: "a.U", Kind: KindType, Probes: []Probe{{Counter: 0, Method: "N", Sites: []Site{
			{Index: 0, Line: 3, Guard: -1, Outcomes: []Outcome{{Counter: 1, Branch: 0, Role: RoleLoopBody}}},
		}}}})
	})
	if _, err := Decode(s); err != nil {
		t.Fatalf("the same branch index in two classes: %v", err)
	}
}

func TestDecodeRejectsAGuardThatNamesNoOutcomeOfTheClass(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[1].Guard = 3 })
	if _, err := Decode(s); err == nil {
		t.Fatal("guard 3 of 3 outcomes: no error")
	}
	s = withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Guard = 2 })
	if _, err := Decode(s); err != nil {
		t.Fatalf("a guard on an outcome that comes later in the class: %v", err)
	}
}

func TestDecodeRejectsVersionTwo(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a"}))
	b[0] = 2
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 2: no error")
	}
}

func TestDecodeRejectsARoutineOnAnOutcomeThatIsNotFallThrough(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Outcomes[1].Routine = RoutineErrorReturn })
	if _, err := Decode(s); err == nil {
		t.Fatal("routine on TAKEN: no error")
	}
	s = withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[0].Outcomes[0].Routine = RoutineErrorReturn })
	if _, err := Decode(s); err != nil {
		t.Fatalf("routine on FALL_THROUGH: %v", err)
	}
}

func TestDecodeRejectsALabelOnAnOutcomeThatIsNotACase(t *testing.T) {
	s := withSites(func(p *Package) {
		p.Classes[0].Probes[0].Sites[0].Outcomes[1].Label = []Part{{PartCode, "x"}}
	})
	if _, err := Decode(s); err == nil {
		t.Fatal("label on TAKEN: no error")
	}
	s = withSites(func(p *Package) {
		o := &p.Classes[0].Probes[0].Sites[1].Outcomes[0]
		o.Role, o.Label = RoleCase, []Part{{PartCode, "x"}}
	})
	if _, err := Decode(s); err != nil {
		t.Fatalf("label on CASE: %v", err)
	}
}

func TestDecodeRejectsAGuardOnItsOwnSite(t *testing.T) {
	s := withSites(func(p *Package) { p.Classes[0].Probes[0].Sites[1].Guard = 2 })
	if _, err := Decode(s); err == nil {
		t.Fatal("guard on an outcome of the same site: no error")
	}
}

func TestDecodeRejectsAGuardInAnotherProbe(t *testing.T) {
	s := withSites(func(p *Package) {
		c := &p.Classes[0]
		c.Probes = append(c.Probes, Probe{Counter: 0, Method: "N", Sites: []Site{
			{Index: 2, Line: 9, Guard: 0, Outcomes: []Outcome{{Counter: 1, Branch: 3, Role: RoleLoopBody}}},
		}})
	})
	if _, err := Decode(s); err == nil {
		t.Fatal("guard on an outcome of another probe: no error")
	}
}

func TestDecodeRejectsABadLineRange(t *testing.T) {
	for _, r := range []LineRange{{File: "f.go", First: 0, Last: 3}, {File: "f.go", First: 5, Last: 4}} {
		s := withSites(func(p *Package) {
			p.Classes[0].Probes[0].Sites[0].Outcomes[0].Guarded = []LineRange{r}
		})
		if _, err := Decode(s); err == nil {
			t.Errorf("guarded %+v: no error", r)
		}
		s = withSites(func(p *Package) {
			p.Classes[0].Probes[0].Sites[0].Outcomes[0].Partly = []LineRange{r}
		})
		if _, err := Decode(s); err == nil {
			t.Errorf("partly %+v: no error", r)
		}
	}
}

func TestDecodeRejectsVersionThree(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a"}))
	b[0] = 3
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 3: no error")
	}
}

func TestDecodeRejectsVersionFour(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a"}))
	b[0] = 4
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 4: no error")
	}
}

func TestDecodeRejectsAHugePackageCount(t *testing.T) {
	_, err := Decode("\x07\x00\x00\x00\x00\x00\x01\x00\x00\x01\xff\xff\xff\xff\x07")
	if err == nil || !strings.Contains(err.Error(), "count longer than input") {
		t.Fatalf("2^31-1 packages: error %v", err)
	}
}

func TestDecodeRejectsVersionFive(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a"}))
	b[0] = 5
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 5: no error")
	}
}

func TestFileReferencesRoundTrip(t *testing.T) {
	want := &Package{Path: "a", FileReferences: []ClassReferences{{Class: "a/x.go", References: []string{"b", "c"}}, {Class: "a/y.go", References: []string{"d"}}}}
	got, err := Decode(Encode(want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
}

func TestDecodeRejectsAHugeReferenceCount(t *testing.T) {
	_, err := Decode("\x07\x00\x00\x00\x00\x00\x00\x00\xff\xff\xff\xff\x07")
	if err == nil || !strings.Contains(err.Error(), "count longer than input") {
		t.Fatalf("2^31-1 references: error %v", err)
	}
}

func edgePackage() *Package {
	return &Package{Path: "example.com/p", Name: "p", Counters: 2, Classes: []Class{{
		Name: "example.com/p.T", Kind: KindType,
		Probes: []Probe{
			{Counter: 0, Method: "A", Descriptor: "func()", Edges: []Edge{
				{Kind: EdgeCall, Form: FormMethod, Arity: 1, Owner: "example.com/p.T", Name: "B", Descriptor: "func(int)"},
				{Kind: EdgeCreates, Form: FormFunction, Generic: true, Arity: 2, Owner: "example.com/q", Name: "Map[...]", Descriptor: "func[A any, B any](A, B)"},
				{Kind: EdgeCall, Form: FormInterface, Owner: "example.com/q.I", Name: "M", Descriptor: "func()"},
				{Kind: EdgeCall, Form: FormUnnamed, Owner: "interface{M()}", Name: "M", Descriptor: "func()"},
			}},
			{Counter: 1, Method: "B", Descriptor: "func(int)", Edges: []Edge{
				{Kind: EdgeCall, Form: FormMethod, Owner: "example.com/p.T", Name: "B", Descriptor: "func(int)", Arity: 1},
			}},
		},
	}}}
}

func TestEdgesRoundTrip(t *testing.T) {
	want := edgePackage()
	got, err := Decode(Encode(want))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, want)
	}
}

func TestEdgeStringsAreStoredOncePerPackage(t *testing.T) {
	p := edgePackage()
	if n := strings.Count(Encode(p), "example.com/p.T"); n != 2 {
		t.Fatalf("owner stored %d times, want once in the table and once as the class name", n)
	}
	one := len(Encode(p))
	for i := 0; i < 50; i++ {
		p.Classes[0].Probes[1].Edges = append(p.Classes[0].Probes[1].Edges, p.Classes[0].Probes[0].Edges[1])
	}
	if grow := len(Encode(p)) - one; grow > 50*8 {
		t.Fatalf("50 repeated edges grew the manifest by %d bytes", grow)
	}
}

func TestDecodeRejectsAnEdgeStringOutOfRange(t *testing.T) {
	p := &Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Method: "M", Edges: []Edge{{Kind: EdgeCall, Form: FormMethod, Owner: "a.T", Name: "M", Descriptor: "func()"}}}}}}}
	good := Encode(p)
	if _, err := Decode(good); err != nil {
		t.Fatal(err)
	}
	// The last three bytes of the class's probe list end with the edge: kind,
	// form, generic, arity, then three table indices.
	b := []byte(good)
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == 2 {
			b[i] = 9
			break
		}
	}
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("string index 9 of 3: no error")
	}
}

func TestDecodeRejectsAnUnknownEdgeKindOrForm(t *testing.T) {
	for _, mutate := range []func(*Edge){
		func(e *Edge) { e.Kind = 0 },
		func(e *Edge) { e.Kind = 3 },
		func(e *Edge) { e.Form = 0 },
		func(e *Edge) { e.Form = 5 },
	} {
		e := Edge{Kind: EdgeCall, Form: FormMethod, Owner: "a.T", Name: "M", Descriptor: "func()"}
		mutate(&e)
		p := &Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Method: "M", Edges: []Edge{e}}}}}}
		if _, err := Decode(Encode(p)); err == nil {
			t.Errorf("edge %+v: no error", e)
		}
	}
}

func TestDecodeRejectsAHugeEdgeCount(t *testing.T) {
	s := Encode(&Package{Path: "a", Counters: 1, Classes: []Class{{Name: "a.T", Kind: KindType, Probes: []Probe{{Method: "M"}}}}})
	b := []byte(s)
	// The edge count is the byte before the site count: set it to 2^31-1.
	i := len(b) - 1 - 3
	huge := append(append([]byte{}, b[:i]...), 0xff, 0xff, 0xff, 0xff, 0x07)
	huge = append(huge, b[i+1:]...)
	if _, err := Decode(string(huge)); err == nil {
		t.Fatal("2^31-1 edges accepted")
	}
}

func TestDecodeRejectsVersionSix(t *testing.T) {
	b := []byte(Encode(&Package{Path: "a"}))
	b[0] = 6
	if _, err := Decode(string(b)); err == nil {
		t.Fatal("version 6: no error")
	}
}
