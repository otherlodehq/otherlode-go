package fwweave

import (
	"strings"
	"testing"
)

const sample = `package p

type T struct{ a int }

type (
	U struct{}
)

func F() {}

func (t *T) M() {}

func (t T) V() {}

func (g *G[K]) Gen() {}
`

func TestDeclarationsAreKeyedByName(t *testing.T) {
	ds, err := Declarations("p.go", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"type T", "type U", "func F", "T.M", "T.V", "G.Gen"} {
		span, ok := ds[k]
		if !ok || span[0] >= span[1] {
			t.Errorf("no span for %q: %v", k, ds)
		}
	}
	if got := sample[ds["func F"][0]:ds["func F"][1]]; got != "func F() {}" {
		t.Errorf("func F spans %q", got)
	}
}

func TestSpliceKeepsEveryLine(t *testing.T) {
	src := "a\nb\nc\n"
	out, err := Splice("x.go", []byte(src), []Insertion{{Off: 3, Text: "; two"}, {Off: 0, Del: 1, Text: "one"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "//line x.go:1\none\nb; two\nc\n"; string(out) != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	if strings.Count(string(out), "\n") != strings.Count(src, "\n")+1 {
		t.Error("a line moved")
	}
}

func TestSpliceRefusesALineBreakAndAnOverlap(t *testing.T) {
	if _, err := Splice("x.go", []byte("abc\n"), []Insertion{{Off: 1, Text: "\n"}}); err == nil {
		t.Error("a line break was accepted")
	}
	if _, err := Splice("x.go", []byte("abcdef\n"), []Insertion{{Off: 1, Del: 3, Text: "x"}, {Off: 2, Text: "y"}}); err == nil {
		t.Error("an overlap was accepted")
	}
}
