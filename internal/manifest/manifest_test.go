package manifest

import (
	"reflect"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	p := &Package{
		Path:     "example.com/shop/orders",
		Counters: 3,
		Classes: []Class{
			{
				Name:       "example.com/shop/orders.Service",
				SourceFile: "service.go",
				Kind:       KindType,
				Probes: []Probe{
					{Counter: 0, Method: "Place", Descriptor: "func(context.Context, string) error", Line: 12, ParamNames: []string{"ctx", "id"}},
					{Counter: 2, Method: "Place.func1", Descriptor: "func()", Line: 14, Lambda: true},
				},
			},
			{
				Name:       "example.com/shop/orders/place.go",
				SourceFile: "place.go",
				Kind:       KindFile,
				Probes:     []Probe{{Counter: 1, Method: "helper", Descriptor: "func(...int) (int, error)", Line: 3, Static: true, ParamNames: []string{"", "_"}}},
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
	if _, err := Decode("\x02\x80\x80\x80\x80\x08"); err == nil {
		t.Fatal("2^31 length accepted")
	}
	if _, err := Decode("\x02\x00\x00\x80\x80\x80\x80\x08\x00\x00"); err == nil {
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
