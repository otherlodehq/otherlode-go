package main

import (
	"path/filepath"
	"slices"
	"testing"
)

const genMod = "example.com/generics"

func genFixture(t *testing.T) []payload {
	t.Helper()
	dir := fixture(t, "generics")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + genMod, "OTHERLODE_EXCLUDE_PACKAGES=" + genMod + "/dep"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	return col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
}

func TestAMethodOfATypeArgumentOfAnOutOfScopeGenericInstanceHasACreatesEdgeFromTheBodyThatUsesTheInstance(t *testing.T) {
	got := genFixture(t)
	hits, _, _ := hitsAfterFirstComplete(got)
	obs := readWire(t, got)
	const file = genMod + "/main.go"
	for _, row := range []struct {
		name, typ string
	}{
		{"row1", "T1"},
		{"row2", "T2"},
		{"row3", "T3"},
		{"row4", "T4"},
		{"row5", "T5"},
		{"row6", "T6"},
		{"row7", "T7"},
		{"row8", "T8"},
		{"row9", "T9"},
		{"row10", "T10"},
		{"row11", "T11"},
		{"row12", "T12"},
		{"row13", "T13"},
		{"row14", "T14"},
	} {
		class := genMod + "/t." + row.typ
		if hits[probeKey{class, "M"}] == 0 {
			t.Errorf("%s.M has no hits", class)
		}
		want := sentEdge{class, "M", "func()", false, true}
		if es := obs.edges[probeKey{file, row.name}]; !slices.Contains(es, want) {
			t.Errorf("%s sends no %+v: %+v", row.name, want, es)
		}
	}
}

func TestAMethodAnInitialiserReachesThroughAnInterfaceHasAPackageVariableLabel(t *testing.T) {
	got := genFixture(t)
	hits, _, _ := hitsAfterFirstComplete(got)
	labels := sentLabels(t, got)
	const pkg = genMod + "/t"
	for k, want := range map[probeKey]labelled{
		{pkg + ".clock", "tick"}:         {kindVariable, pkg + ".Ticked"},
		{pkg + ".clockFn", "tickFn"}:     {kindVariable, pkg + ".TickFn"},
		{pkg + ".clockExpr", "tickExpr"}: {kindVariable, pkg + ".TickExpr"},
		{pkg + ".clockAnon", "tickAnon"}: {kindVariable, pkg + ".Anon"},
		{pkg + ".T17", "String"}:         {kindVariable, genMod + ".viaGeneric"},
	} {
		if hits[k] == 0 {
			t.Errorf("%v has no hits", k)
		}
		if g := labels[k]; g != want {
			t.Errorf("%v: label %+v, want %+v", k, g, want)
		}
	}
}
