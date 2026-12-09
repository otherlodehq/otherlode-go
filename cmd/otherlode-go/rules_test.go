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
