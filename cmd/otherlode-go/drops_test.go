package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const dropsMod = "example.com/drops"
const dropsPkg = dropsMod + "/p"

var (
	textSymbol = regexp.MustCompile(`^(\S+) STEXT`)
	callRef    = regexp.MustCompile(`\tCALL\t(\S+)\(SB\)`)
	funcvalRef = regexp.MustCompile(`(\S+)·f\(SB\)`)
	wrapperEnd = regexp.MustCompile(`(\.gowrap\d+|\.deferwrap\d+|-range\d+|-fm)$`)
	bracketed  = regexp.MustCompile(`\[[^\[\]]*\]`)
)

func probeName(sym string) string {
	rest, ok := strings.CutPrefix(sym, dropsPkg+".")
	if !ok {
		return ""
	}
	rest = bracketed.ReplaceAllString(rest, "[...]")
	if strings.HasPrefix(rest, "(*") {
		if i := strings.Index(rest, ")."); i > 0 {
			return strings.ReplaceAll(rest[i+2:], "[...]", "")
		}
	}
	head, tail, _ := strings.Cut(rest, ".")
	if head == "T" || head == "Box[...]" || head == "G" {
		return strings.ReplaceAll(tail, "[...]", "")
	}
	return rest
}

type textRef struct{ caller, callee string }

func textRefs(out string, probed map[string]bool) (refs map[textRef]bool) {
	refs = map[textRef]bool{}
	var sym string
	for _, line := range strings.Split(out, "\n") {
		if m := textSymbol.FindStringSubmatch(line); m != nil {
			sym = m[1]
			continue
		}
		if sym == "" || !strings.HasPrefix(line, "\t") {
			continue
		}
		var targets []string
		if m := callRef.FindStringSubmatch(line); m != nil {
			targets = append(targets, m[1])
		}
		for _, m := range funcvalRef.FindAllStringSubmatch(line, -1) {
			targets = append(targets, m[1])
		}
		for _, target := range targets {
			caller, callee := resolveProbe(sym, probed), resolveProbe(target, probed)
			if caller != "" && callee != "" && caller != callee {
				refs[textRef{caller, callee}] = true
			}
		}
	}
	return refs
}

func resolveProbe(sym string, probed map[string]bool) string {
	name := probeName(sym)
	for name != "" {
		if probed[name] {
			return name
		}
		next := wrapperEnd.ReplaceAllString(name, "")
		if next == name {
			return ""
		}
		name = next
	}
	return ""
}

const genMethodDrops = `package p

type G struct{}

func (G) mGen[X any](x X) {
	liveGM1()
	func() { liveGM2() }()
}

func sGenMethod() {
	var g G
	g.mGen(1)
	g.mGen("s")
}

func liveGM1() {}

func liveGM2() {}
`

func TestEveryCallTheCompilerKeepsHasAnEdgeFromItsFunctionsProbe(t *testing.T) {
	dir := fixture(t, "drops")
	if goMinor(t) >= 27 {
		if err := os.WriteFile(filepath.Join(dir, "p", "genmethod.go"), []byte(genMethodDrops), 0o644); err != nil {
			t.Fatal(err)
		}
		mod := filepath.Join(dir, "go.mod")
		src, err := os.ReadFile(mod)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(mod, []byte(strings.Replace(string(src), "go 1.26", "go 1.27", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + dropsMod},
		"build", "-gcflags="+dropsPkg+"=-N -l -S", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	obs := readWire(t, got)
	probed := map[string]bool{}
	for k := range obs.probes {
		if strings.HasPrefix(k.class, dropsPkg) {
			if probed[k.method] {
				t.Fatalf("two probes of the fixture are named %s", k.method)
			}
			probed[k.method] = true
		}
	}
	edges := map[textRef]bool{}
	for caller, es := range obs.edges {
		if !strings.HasPrefix(caller.class, dropsPkg) {
			continue
		}
		for _, e := range es {
			edges[textRef{caller.method, e.method}] = true
		}
	}
	refs := textRefs(out, probed)
	for r := range refs {
		if !edges[r] {
			t.Errorf("the compiled text of %s refers to %s, but the probe sends no edge", r.caller, r.callee)
		}
	}
	reached := map[string]bool{}
	for r := range refs {
		reached[r.callee] = true
	}
	for name := range probed {
		if strings.HasPrefix(name, "live") && !reached[name] {
			t.Errorf("the compiled text refers to %s nowhere, so the fixture checks nothing for it", name)
		}
	}
}
