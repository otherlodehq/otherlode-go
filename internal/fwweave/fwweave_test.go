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

const valueSample = `package p

type methodTyp uint

const (
	mSTUB methodTyp = 1 << iota
	mGET
)

const single = "x"

var mALL = mSTUB |
	mGET

var (
	a, b = 1, 2
)
`

func TestConstBlocksAndVarsAreDeclarations(t *testing.T) {
	ds, err := Declarations("p.go", []byte(valueSample))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"const mSTUB":  "const (\n\tmSTUB methodTyp = 1 << iota\n\tmGET\n)",
		"const single": "const single = \"x\"",
		"var mALL":     "mALL = mSTUB |\n\tmGET",
		"var a":        "a, b = 1, 2",
		"var b":        "a, b = 1, 2",
	} {
		span, ok := ds[k]
		if !ok || valueSample[span[0]:span[1]] != want {
			t.Errorf("%q spans %q, want %q", k, valueSample[span[0]:span[1]], want)
		}
	}
}

func TestGoldenNames(t *testing.T) {
	for decl, want := range map[string]string{
		"Mux.handle": "Mux._handle.txt", "Mux.Get": "Mux.Get.txt", "func NewMux": "func NewMux.txt", "func chain": "func _chain.txt", "type node": "type node.txt", "var mALL": "var mALL.txt",
	} {
		if got := GoldenName(decl); got != want {
			t.Errorf("GoldenName(%q) = %q, want %q", decl, got, want)
		}
	}
}
