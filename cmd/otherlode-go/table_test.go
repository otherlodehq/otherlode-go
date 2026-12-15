package main

import (
	"slices"
	"testing"
)

func TestRuntimeVersion(t *testing.T) {
	cases := []struct {
		p    listed
		want string
	}{
		{listed{modVer: "v0.1.0"}, "v0.1.0"},
		{listed{modVer: "v0.1.0", replaced: true}, ""},
		{listed{modVer: "v0.1.0", replaced: true, replVer: "v0.2.0"}, "v0.2.0"},
		{listed{mainMod: true}, ""},
	}
	for _, tc := range cases {
		if got := runtimeVersion(tc.p); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.p, got, tc.want)
		}
	}
}

func TestUnwovenImportersAreTheOutOfScopePackagesThatImportOneInScope(t *testing.T) {
	r := rules{include: []string{"ex.com/m/app", "ex.com/m/x"}, exclude: []string{"ex.com/m/x/gen"}}
	pkgs := []listed{
		{path: "ex.com/m/app", imports: []string{"ex.com/m/x", "fmt"}},
		{path: "ex.com/m/x", imports: []string{"ex.com/m/q"}},
		{path: "ex.com/m/q", imports: []string{"ex.com/m/x [ex.com/m/x.test]"}},
		{path: "ex.com/m/x/gen", imports: []string{"ex.com/m/x"}},
		{path: "ex.com/m/r", imports: []string{"ex.com/m/q", "ex.com/m/xx"}},
		{path: "ex.com/m/main", imports: []string{"ex.com/m/app"}},
		{path: "net/http", std: true, imports: []string{"ex.com/m/x"}},
	}
	want := []string{"ex.com/m/main", "ex.com/m/q", "ex.com/m/x/gen"}
	if got := unwovenImporters(pkgs, r); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAnExternalTestPackageOfAnInScopePackageIsNoUnwovenImporter(t *testing.T) {
	pkgs := []listed{
		{path: "ex.com/m/x", imports: []string{"fmt"}},
		{path: "ex.com/m/x_test", imports: []string{"ex.com/m/x"}, xtest: true},
		{path: "ex.com/m/y_test", imports: []string{"ex.com/m/x"}, xtest: true},
		{path: "ex.com/m/z_test", imports: []string{"ex.com/m/x"}},
	}
	want := []string{"ex.com/m/y_test", "ex.com/m/z_test"}
	if got := unwovenImporters(pkgs, rules{include: []string{"ex.com/m/x"}}); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
