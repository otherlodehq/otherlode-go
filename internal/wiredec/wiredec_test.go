package wiredec

import (
	"encoding/binary"
	"errors"
	"testing"
)

type buf struct{ b []byte }

func (w *buf) varint(field int, v uint64) *buf {
	w.b = binary.AppendUvarint(w.b, uint64(field)<<3)
	w.b = binary.AppendUvarint(w.b, v)
	return w
}

func (w *buf) bytes(field int, v []byte) *buf {
	w.b = binary.AppendUvarint(w.b, uint64(field)<<3|2)
	w.b = binary.AppendUvarint(w.b, uint64(len(v)))
	w.b = append(w.b, v...)
	return w
}

func (w *buf) str(field int, v string) *buf { return w.bytes(field, []byte(v)) }

func TestDecodeManifestReadsNestedAndRepeatedFields(t *testing.T) {
	probe := (&buf{}).varint(1, 7).varint(2, 3).str(4, "example.com/p.T").str(5, "Run").varint(7, 12).b
	probe2 := (&buf{}).varint(1, 7).varint(2, 4).varint(3, 2).varint(8, 1).str(18, "ab12").varint(21, 0).b
	res := (&buf{}).str(1, "svc").varint(7, 1).b
	m := (&buf{}).bytes(3, probe).bytes(3, probe2).bytes(14, res).varint(17, 5).b
	got, err := DecodeManifest(m)
	if err != nil {
		t.Fatal(err)
	}
	ps := got.Msgs(3)
	if len(ps) != 2 || ps[0].Str(4) != "example.com/p.T" || ps[0].Str(5) != "Run" || ps[0].Int(7) != 12 {
		t.Fatalf("probes %+v", ps)
	}
	if !ps[1].Has(8) || ps[1].Int(8) != 1 || ps[1].Has(9) || !ps[1].Has(21) || ps[1].Int(21) != 0 || ps[1].Str(18) != "ab12" {
		t.Fatalf("presence %+v", ps[1])
	}
	if r := got.Msg(14); r == nil || r.Str(1) != "svc" || !r.Bool(7) || got.Int(17) != 5 {
		t.Fatalf("resource %+v", r)
	}
	if got.Msg(27) != nil {
		t.Fatal("absent message is not nil")
	}
}

func TestDecodeDeltaBatch(t *testing.T) {
	d := (&buf{}).varint(1, 7).varint(2, 3).varint(5, 9).b
	b := (&buf{}).bytes(2, d).varint(6, 2).varint(8, 1).b
	got, err := DecodeDeltaBatch(b)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Bool(8) || got.Int(6) != 2 || got.Msgs(2)[0].Int(5) != 9 {
		t.Fatalf("batch %+v", got)
	}
}

func TestDecodeRefusesWhatItCannotReadAndNeverSkipsIt(t *testing.T) {
	cases := map[string][]byte{
		"unknown field":     (&buf{}).varint(99, 1).b,
		"wrong wire type":   (&buf{}).varint(3, 1).b,
		"string as varint":  (&buf{}).str(17, "x").b,
		"truncated length":  append((&buf{}).b, 0x1a, 0x05, 'a'),
		"bad key":           {0x80},
		"fixed32":           {0x0d, 1, 2, 3, 4},
		"unknown in nested": (&buf{}).bytes(14, (&buf{}).varint(77, 1).b).b,
	}
	for name, in := range cases {
		_, err := DecodeManifest(in)
		var de *Error
		if !errors.As(err, &de) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	_, err := DecodeManifest((&buf{}).varint(99, 1).b)
	var de *Error
	if !errors.As(err, &de) || de.Message != "ProbeManifest" || de.Field != 99 {
		t.Fatalf("error %+v", de)
	}
}

func TestLastScalarWins(t *testing.T) {
	got, err := DecodeManifest((&buf{}).varint(17, 1).varint(17, 4).b)
	if err != nil || got.Int(17) != 4 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestDecodeReadsAnOutsideCallerOnAProbe(t *testing.T) {
	caller := (&buf{}).varint(1, 3).str(2, "example.com/p.Reg").b
	blank := (&buf{}).varint(1, 3).b
	probe := (&buf{}).varint(1, 7).varint(3, 1).str(5, "Run").bytes(27, caller).b
	probe2 := (&buf{}).varint(1, 7).varint(3, 1).str(5, "Quiet").bytes(27, blank).b
	probe3 := (&buf{}).varint(1, 7).varint(3, 1).str(5, "Free").b
	got, err := DecodeManifest((&buf{}).bytes(3, probe).bytes(3, probe2).bytes(3, probe3).b)
	if err != nil {
		t.Fatal(err)
	}
	ps := got.Msgs(3)
	if oc := ps[0].Msg(27); oc == nil || oc.Int(1) != 3 || oc.Str(2) != "example.com/p.Reg" {
		t.Errorf("outside caller %+v", oc)
	}
	if oc := ps[1].Msg(27); oc == nil || oc.Int(1) != 3 || oc.Has(2) || oc.Str(2) != "" {
		t.Errorf("blank variable's outside caller %+v", oc)
	}
	if ps[2].Msg(27) != nil || ps[2].Has(27) {
		t.Error("a probe with no outside caller reads as having one")
	}
	if _, err := DecodeManifest((&buf{}).bytes(3, (&buf{}).bytes(27, (&buf{}).varint(3, 1).b).b).b); err == nil {
		t.Error("an unknown field of an outside caller was skipped")
	}
}
