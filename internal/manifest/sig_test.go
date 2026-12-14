package manifest

import (
	"slices"
	"testing"
)

func TestSigRoundTrips(t *testing.T) {
	for _, tc := range []struct {
		qual            string
		params, results []string
	}{
		{"", nil, nil},
		{"", []string{"int"}, nil},
		{"example.com/p", []string{"[]uint8", "...string"}, []string{"int", "error"}},
	} {
		q, p, r := SplitSig(JoinSig(tc.qual, tc.params, tc.results))
		if q != tc.qual || !slices.Equal(p, tc.params) || !slices.Equal(r, tc.results) {
			t.Errorf("%+v came back as %q %q %q", tc, q, p, r)
		}
	}
}

func TestSigMatch(t *testing.T) {
	sig := func(params []string, results ...string) string { return JoinSig("", params, results) }
	for _, tc := range []struct {
		name string
		a, b string
		want bool
	}{
		{"equal", sig([]string{"int"}, "error"), sig([]string{"int"}, "error"), true},
		{"different parameter", sig([]string{"int"}), sig([]string{"string"}), false},
		{"different result count", sig(nil, "int"), sig(nil), false},
		{"type parameter on one side matches any type of the same arity", sig(nil, "?"), sig(nil, "int"), true},
		{"type parameter inside a composite", sig([]string{"[]?"}), sig([]string{"map[string]int"}), true},
		{"type parameter does not match another arity", sig([]string{"?"}), sig([]string{"int", "int"}), false},
		{"type parameter does not match a variadic", sig([]string{"?"}), sig([]string{"...int"}), false},
		{"qualifier", JoinSig("p", nil, nil), JoinSig("q", nil, nil), false},
		{"qualifier with a type parameter", JoinSig("p", []string{"?"}, nil), JoinSig("q", []string{"int"}, nil), false},
		{"same qualifier with a type parameter", JoinSig("p", []string{"?"}, nil), JoinSig("p", []string{"int"}, nil), true},
	} {
		if got := SigMatch(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: SigMatch = %v, want %v", tc.name, got, tc.want)
		}
		if got := SigMatch(tc.b, tc.a); got != tc.want {
			t.Errorf("%s reversed: SigMatch = %v, want %v", tc.name, got, tc.want)
		}
	}
}
