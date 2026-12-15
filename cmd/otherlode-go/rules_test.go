package main

import "testing"

func TestRulesMatchOnSegments(t *testing.T) {
	r := rules{include: splitRules(" example.com/shop/ ,example.com/lib"), exclude: splitRules("example.com/shop/gen")}
	cases := map[string]bool{
		"example.com/shop":              true,
		"example.com/shop/orders":       true,
		"example.com/shopping":          false,
		"example.com/shop/gen":          false,
		"example.com/shop/gen/x":        false,
		"example.com/shop/generated":    true,
		"example.com/lib":               true,
		"example.com":                   false,
		"go.otherlode.dev/go/otherlode": false,
	}
	for path, want := range cases {
		if got := r.match(path); got != want {
			t.Errorf("match(%q) = %v", path, got)
		}
	}
	if (rules{include: []string{"go.otherlode.dev"}}).match("go.otherlode.dev/go/otherlode") {
		t.Error("the runtime's module matched")
	}
}

func TestARuleOnAPackageCoversItsExternalTestPackageAndNoOtherPath(t *testing.T) {
	r := rules{include: []string{"ex.com/p"}}
	if !r.matchPackage("ex.com/p_test", true) {
		t.Error("the rule on p does not cover p_test, its external test package")
	}
	if r.matchPackage("ex.com/p_test", false) {
		t.Error("a plain package named p_test is covered by the rule on p")
	}
	if (rules{include: []string{"ex.com/q"}}).matchPackage("ex.com/p_test", true) {
		t.Error("the rule on a sibling covers p_test")
	}
	if !(rules{include: []string{"ex.com"}}).matchPackage("ex.com/p_test", true) {
		t.Error("the rule on a parent does not cover p_test")
	}
	if (rules{include: []string{"ex.com"}, exclude: []string{"ex.com/p"}}).matchPackage("ex.com/p_test", true) {
		t.Error("p_test is covered although p is excluded")
	}
}

func TestExternalTestNamesThePackageOnlyForTheTestVariant(t *testing.T) {
	cases := []struct {
		full   string
		tested string
		ok     bool
	}{
		{"ex.com/p_test [ex.com/p.test]", "ex.com/p", true},
		{"ex.com/p_test", "", false},
		{"ex.com/p [ex.com/p.test]", "", false},
		{"ex.com/p_test [ex.com/q.test]", "", false},
		{"ex.com/p_test [ex.com/p.test]x", "", false},
	}
	for _, c := range cases {
		if tested, ok := externalTest(c.full); tested != c.tested || ok != c.ok {
			t.Errorf("externalTest(%q) = %q, %v", c.full, tested, ok)
		}
	}
}
