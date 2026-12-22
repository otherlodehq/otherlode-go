package weave

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const taggedSource = `package p

import "io"

type S = int

type Box[T any] struct{ v T }

type I interface {
	M(struct{ A int "secret-imethod" })
}

func direct(struct{ A int "secret" }) {}

func composed(*struct{ A int "secret" }, []struct{ A int "secret" }, [2]struct{ A int "secret" }, map[struct{ A int "secret" }]struct{ B int "secret" }, chan struct{ A int "secret" }) {
}

func funcs(func(struct{ A int "secret" }) struct{ B int "secret" }) {}

func nested(struct {
	A struct {
		B int ` + "`" + `json:"secret \"quoted\""` + "`" + `
	} "secret-outer"
}) {
}

func variadic(...struct{ A int "secret" }) {}

func results() (struct{ A int "secret" }, Box[struct{ A int "secret" }]) { panic(1) }

func iface(interface{ M(struct{ A int "secret" }) }) {}

func constrained[T ~struct{ A int "secret" }](T) {}

func (Box[T]) Method(struct{ A T "secret" }) {}

func caller(v interface{ M(struct{ A int "secret" }) }, w interface {
	io.Writer
	N(struct{ A int "secret" })
}) {
	v.M(struct{ A int "secret" }{})
	w.Write(nil)
	direct(struct{ A int "secret" }{})
}

func generic[T any](T) {}

type Reader struct{}

func (Reader) Read(struct{ A int "secret" }) {}

var initialised any = struct {
	A int "secret-var"
}{}

var fromVar = func(struct{ A int "secret-varfunc" }) {}

func closures() {
	f := func(struct{ A int "secret-closure" }) {}
	generic(any(struct{ A int "secret-converted" }{}))
	generic(struct{ A int "secret-typearg" }{})
	var e struct {
		Reader "secret-embedded"
	}
	e.Read(struct{ A int "secret" }{})
	m := e.Read
	_, _, _ = f, m, any(e)
}
`

func TestNoStructTagReachesTheManifest(t *testing.T) {
	m := weaveOne(t, Options{Path: "example.com/p"}, Input{Name: "a.go", Src: []byte(taggedSource)}).Manifest
	all := fmt.Sprintf("%+v", *m)
	for _, at := range strings.Split(all, "secret")[1:] {
		t.Errorf("a tag is in the manifest: secret%.60s", at)
	}
	class := m.Path + "/a.go"
	for name, want := range map[string]string{
		"direct":           "func(struct{A int})",
		"composed":         "func(*struct{A int}, []struct{A int}, [2]struct{A int}, map[struct{A int}]struct{B int}, chan struct{A int})",
		"funcs":            "func(func(struct{A int}) struct{B int})",
		"nested":           "func(struct{A struct{B int}})",
		"variadic":         "func(...struct{A int})",
		"results":          "func() (struct{A int}, " + m.Path + ".Box[struct{A int}])",
		"iface":            "func(interface{M(struct{A int})})",
		"constrained[...]": "func[T ~struct{A int}](T)",
	} {
		if got := probe(t, m, class, name).Descriptor; got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	var owners []string
	for _, e := range probe(t, m, class, "caller").Edges {
		owners = append(owners, e.Owner)
	}
	for _, want := range []string{"interface{M(struct{A int})}", "interface{N(struct{A int}); io.Writer}"} {
		if !strings.Contains(strings.Join(owners, "\n"), want) {
			t.Errorf("no edge owned by %s in %q", want, owners)
		}
	}
}

func TestStructTagsInConditionsAreLiteralParts(t *testing.T) {
	m := weaveOne(t, Options{}, Input{Name: "a.go", Src: []byte(`package p

func f(v any) {
	if v == (struct{ A int "secret-if" }{}) {
		return
	}
	switch v {
	case struct{ A int "secret-case" }{}:
	}
	switch v.(type) {
	case struct{ A int "secret-type" }:
	}
}
`)}).Manifest
	var literal, code []string
	for _, s := range probe(t, m, m.Path+"/a.go", "f").Sites {
		parts := s.Condition
		for _, o := range s.Outcomes {
			parts = append(parts, o.Label...)
		}
		for _, p := range parts {
			if p.Kind == manifest.PartStringLiteral {
				literal = append(literal, p.Text)
			} else {
				code = append(code, p.Text)
			}
		}
	}
	for _, want := range []string{"secret-if", "secret-case", "secret-type"} {
		if !slices.Contains(literal, want) {
			t.Errorf("%s is not a literal part: %q", want, literal)
		}
	}
	if s := strings.Join(code, "\n"); strings.Contains(s, "secret") {
		t.Errorf("a tag is in code text: %q", s)
	}
}
