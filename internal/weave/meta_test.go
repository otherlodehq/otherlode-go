package weave

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"go.otherlode.dev/go/internal/manifest"
)

func manifestOf(t *testing.T, src string) *manifest.Package {
	t.Helper()
	return weaveOne(t, Options{Path: "example.com/p", ScopedRanges: true}, Input{Name: "/p/p.go", Src: []byte(src + decls)}).Manifest
}

func conds(t *testing.T, src, method string) []string {
	t.Helper()
	var out []string
	for _, st := range sitesOf(t, manifestOf(t, src), method) {
		out = append(out, render(st.Condition))
	}
	return out
}

func labels(st manifest.Site) []string {
	var out []string
	for _, o := range st.Outcomes {
		out = append(out, render(o.Label))
	}
	return out
}

func byRole(t *testing.T, st manifest.Site, role manifest.Role) manifest.Outcome {
	t.Helper()
	for _, o := range st.Outcomes {
		if o.Role == role {
			return o
		}
	}
	t.Fatalf("no %v outcome in %+v", role, st)
	return manifest.Outcome{}
}

func lineText(rs []manifest.LineRange) string {
	var out []string
	for _, r := range rs {
		if r.File != "p.go" {
			out = append(out, "bad file "+r.File)
		}
		if r.First == r.Last {
			out = append(out, fmt.Sprint(r.First))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", r.First, r.Last))
		}
	}
	return strings.Join(out, ",")
}

func TestPackageNameIsRecorded(t *testing.T) {
	if got := manifestOf(t, "package orders\n\nfunc F() {}\n").Name; got != "orders" {
		t.Fatalf("name %q", got)
	}
}

func TestConditionTextIsNormalised(t *testing.T) {
	src := `package p

func x() int { return 1 }

func F(y bool, s string, r rune) {
	if y /* why */ &&
		s == "a\tb" { // trailing
	}
	if s == ` + "`raw\\n`" + ` {
	}
	if func() bool { return y /* in */ }() {
	}
	if r == 'a' {
	}
	if (x() > 0 ||
		y) {
	}
	if s == "a" + "b" {
	}
}
`
	got := conds(t, src, "F")
	want := []string{"y && s == {s:a\tb}", "s == {s:raw\\n}", "{f}()", "r == 'a'", "(x() > 0 || y)", "s == {s:a} + {s:b}"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestConditionPartKinds(t *testing.T) {
	m := manifestOf(t, "package p\n\nfunc F(s string) {\n\tif s == \"a\" && func() bool { return true }() {\n\t}\n}\n")
	want := []manifest.Part{
		{Kind: manifest.PartCode, Text: "s == "}, {Kind: manifest.PartStringLiteral, Text: "a"},
		{Kind: manifest.PartCode, Text: " && "}, {Kind: manifest.PartPlaceholder}, {Kind: manifest.PartCode, Text: "()"},
	}
	if got := sitesOf(t, m, "F")[0].Condition; !slices.Equal(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestNormalizeLeavesAnAllPlaceholderConditionEmpty(t *testing.T) {
	ph := manifest.Part{Kind: manifest.PartPlaceholder}
	if got := normalize([]manifest.Part{ph, ph}); got != nil {
		t.Fatalf("got %+v", got)
	}
	if got := normalize([]manifest.Part{ph, {Kind: manifest.PartCode, Text: "()"}}); len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestConditionsOfEachSiteKind(t *testing.T) {
	src := `package p

func F(x any, n int, items []int, c chan int, m map[string]int) {
	switch n + 1 {
	case 1:
	}
	switch {
	case n > 1:
	}
	switch v := x.(type) {
	case int:
		_ = v
	}
	select {
	case <-c:
	}
	for i := 0; i < n; i++ {
	}
	for range items {
	}
	for k, v := range m {
		_, _ = k, v
	}
	for n > 0 {
		n--
	}
}
`
	got := conds(t, src, "F")
	want := []string{"n + 1", "", "v := x.(type)", "", "i < n", "range items", "range m", "n > 0"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestCaseLabels(t *testing.T) {
	src := `package p

func F(x any, s string, c chan string, d chan<- string) {
	switch s {
	case "a", "b" + "c":
	case s + "d":
	default:
	}
	switch x.(type) {
	case int, *string, map[string]int:
	case nil:
	}
	select {
	case v := <-c:
		_ = v
	case d <- "x":
	default:
	}
}
`
	sites := sitesOf(t, manifestOf(t, src), "F")
	if got, want := labels(sites[0]), []string{"{s:a}, {s:b} + {s:c}", "s + {s:d}", ""}; !slices.Equal(got, want) {
		t.Errorf("switch labels %q, want %q", got, want)
	}
	if got, want := labels(sites[1]), []string{"int, *string, map[string]int", "nil", ""}; !slices.Equal(got, want) {
		t.Errorf("type switch labels %q, want %q", got, want)
	}
	if got, want := labels(sites[2]), []string{"v := <-c", "d <- {s:x}", ""}; !slices.Equal(got, want) {
		t.Errorf("select labels %q, want %q", got, want)
	}
}

func keysOf(st manifest.Site) []string {
	out := []string{st.Key}
	for _, o := range st.Outcomes {
		out = append(out, o.Key)
	}
	return out
}

func TestKeysAreStableAcrossAChangeOfPosition(t *testing.T) {
	src := "package p\n\nfunc F(y bool) {\n\ta()\n\tif y {\n\t\tb()\n\t}\n\tswitch {\n\tcase y:\n\t}\n}\n"
	shifted := strings.Replace(src, "package p\n", "package p\n\n\n// comment\n", 1)
	shifted = strings.Replace(shifted, "if y {", "if   y   { // note", 1)
	a, b := sitesOf(t, manifestOf(t, src), "F"), sitesOf(t, manifestOf(t, shifted), "F")
	if len(a) != 2 || len(b) != 2 {
		t.Fatalf("sites %d %d", len(a), len(b))
	}
	for i := range a {
		ka, kb := keysOf(a[i]), keysOf(b[i])
		if !slices.Equal(ka, kb) {
			t.Errorf("site %d keys moved: %q vs %q", i, ka, kb)
		}
		for _, k := range ka {
			if len(k) != 32 || strings.Trim(k, "0123456789abcdef") != "" {
				t.Errorf("site %d key %q is not 32 lowercase hex digits", i, k)
			}
		}
	}
	if a[0].Key == a[1].Key || a[0].Outcomes[0].Key == a[0].Outcomes[1].Key {
		t.Errorf("keys repeat: %q", keysOf(a[0]))
	}
}

func TestKeyChangesWithTheStatementBefore(t *testing.T) {
	one := sitesOf(t, manifestOf(t, "package p\n\nfunc F(y bool) {\n\ta()\n\tif y {\n\t}\n}\n"), "F")[0]
	two := sitesOf(t, manifestOf(t, "package p\n\nfunc F(y bool) {\n\tb()\n\tif y {\n\t}\n}\n"), "F")[0]
	if one.Key == "" || one.Key == two.Key {
		t.Fatalf("keys %q %q", one.Key, two.Key)
	}
	first := sitesOf(t, manifestOf(t, "package p\n\nfunc F(y bool) {\n\tif y {\n\t}\n}\n"), "F")[0]
	if first.Key == "" || first.Key == one.Key {
		t.Fatalf("a first statement and one after a call share a key: %q", first.Key)
	}
}

func TestKeyChangesWithTheCondition(t *testing.T) {
	one := sitesOf(t, manifestOf(t, "package p\n\nfunc F(y, z bool) {\n\tif y {\n\t}\n}\n"), "F")[0]
	two := sitesOf(t, manifestOf(t, "package p\n\nfunc F(y, z bool) {\n\tif z {\n\t}\n}\n"), "F")[0]
	if one.Key == two.Key {
		t.Fatalf("one key %q", one.Key)
	}
}

func TestEqualFingerprintsInOneMethodGetNoKeys(t *testing.T) {
	src := "package p\n\nfunc F(y bool) {\n\ta()\n\tif y {\n\t}\n\ta()\n\tif y {\n\t}\n\tif !y {\n\t}\n}\n\nfunc G(y bool) {\n\ta()\n\tif y {\n\t}\n}\n"
	m := manifestOf(t, src)
	f := sitesOf(t, m, "F")
	for _, i := range []int{0, 1} {
		for _, k := range keysOf(f[i]) {
			if k != "" {
				t.Errorf("site %d has key %q", i, k)
			}
		}
	}
	if f[2].Key == "" {
		t.Errorf("a distinct site has no key")
	}
	g := sitesOf(t, m, "G")[0]
	if g.Key == "" || g.Key == f[2].Key {
		t.Errorf("the same condition in another method: %q", g.Key)
	}
}

func TestMethodsKeepTheirOwnKeys(t *testing.T) {
	src := "package p\n\nfunc F(y bool) {\n\tif y {\n\t}\n}\n\nfunc G(y bool) {\n\tif y {\n\t}\n}\n"
	m := manifestOf(t, src)
	f, g := sitesOf(t, m, "F")[0], sitesOf(t, m, "G")[0]
	if f.Key == "" || g.Key == "" || f.Key == g.Key {
		t.Fatalf("keys %q %q", f.Key, g.Key)
	}
}

func TestAnOutcomeKeyThatRepeatsInASiteDropsEveryKeyOfTheSite(t *testing.T) {
	src := "package p\n\nfunc F(c chan int, d chan int) {\n\tselect {\n\tcase <-c:\n\tcase <-c:\n\tcase <-d:\n\t}\n}\n"
	st := sitesOf(t, manifestOf(t, src), "F")[0]
	for _, k := range keysOf(st) {
		if k != "" {
			t.Fatalf("keys %q: a site whose outcome key repeats keeps a key", keysOf(st))
		}
	}
}

func TestGuardIsTheInnermostEnclosingOutcome(t *testing.T) {
	src := `package p

func F(y, z bool, x int) {
	if y {
		if z {
		}
	} else if z {
	}
	switch x {
	case 1:
		if y {
		}
	}
	if y {
		func() {
			if z {
			}
		}()
	}
	for range 3 {
		if y {
		}
	}
}
`
	m := manifestOf(t, src)
	s := sitesOf(t, m, "F")
	// order: if y(0), if z(1), else-if z(2), switch(3), if y in case(4), if y(5), for(6), if y in for(7)
	type g struct{ site, outSite, role int }
	guardOf := func(i int) int { return s[i].Guard }
	branch := func(site int, role manifest.Role) int { return byRole(t, s[site], role).Branch }
	if guardOf(0) != -1 {
		t.Errorf("first guard %d", guardOf(0))
	}
	if guardOf(1) != branch(0, manifest.RoleFallThrough) {
		t.Errorf("nested then guard %d, want %d", guardOf(1), branch(0, manifest.RoleFallThrough))
	}
	if guardOf(2) != branch(0, manifest.RoleTaken) {
		t.Errorf("else-if guard %d, want %d", guardOf(2), branch(0, manifest.RoleTaken))
	}
	if guardOf(4) != s[3].Outcomes[0].Branch {
		t.Errorf("clause guard %d, want %d", guardOf(4), s[3].Outcomes[0].Branch)
	}
	if guardOf(5) != -1 {
		t.Errorf("if after the switch guard %d", guardOf(5))
	}
	if guardOf(7) != s[6].Outcomes[0].Branch {
		t.Errorf("loop body guard %d", guardOf(7))
	}
	closure := sitesOf(t, m, "F.func1")
	if len(closure) != 1 || closure[0].Guard != -1 {
		t.Errorf("closure sites %+v", closure)
	}
	if len(s) != 8 {
		t.Errorf("%d sites in F", len(s))
	}
}

func TestIndicesFollowManifestOrderThenSourceOrder(t *testing.T) {
	src := `package p

type T struct{}

func (T) A(y bool) {
	if y {
	}
	f := func() {
		if y {
		}
	}
	f()
}

func (T) B(y bool) {
	for range 3 {
	}
	if y {
	}
}

func H(y bool) {
	if y {
	}
}
`
	m := manifestOf(t, src)
	type row struct {
		method  string
		site    int
		branch  []int
		counter int
	}
	var got []string
	for _, c := range m.Classes {
		for _, p := range c.Probes {
			for _, st := range p.Sites {
				var bs []int
				for _, o := range st.Outcomes {
					bs = append(bs, o.Branch)
				}
				got = append(got, fmt.Sprintf("%s %s site %d branches %v", c.Name[strings.LastIndex(c.Name, "/")+1:], p.Method, st.Index, bs))
			}
		}
	}
	want := []string{
		"p.T A site 0 branches [0 1]",
		"p.T A.func1 site 1 branches [2 3]",
		"p.T B site 2 branches [4]",
		"p.T B site 3 branches [5 6]",
		"p.go H site 0 branches [0 1]",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOutcomeListOrder(t *testing.T) {
	src := `package p

func F(x int, c chan int) {
	switch x {
	default:
	case 1:
	case 2:
	}
	select {
	default:
	case <-c:
	}
	if x > 0 {
	}
}
`
	got := shapes(t, src, "F")
	want := []string{"L4 [CASE(1) CASE(2) DEFAULT]", "L9 [CASE(<-c) DEFAULT]", "L13 [TAKEN FALL_THROUGH]"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func TestGuardedLines(t *testing.T) {
	src := `package p

func F(y bool, x int) {
	if y {
		a()
		b()
	}
	if y {
		a()
	} else {
		b()
	}
	if y { a() } else { b() }
	switch x {
	case 1: a()
	case 2:
		b()
		c()
	}
	for x > 0 {
		x--
	}
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	check := func(site int, role manifest.Role, idx int, guarded, partly string) {
		t.Helper()
		var o manifest.Outcome
		n := 0
		for _, c := range s[site].Outcomes {
			if c.Role == role {
				if n == idx {
					o = c
				}
				n++
			}
		}
		if g, p := lineText(o.Guarded), lineText(o.Partly); g != guarded || p != partly {
			t.Errorf("site %d %v #%d: guarded %q partly %q, want %q %q", site, role, idx, g, p, guarded, partly)
		}
	}
	check(0, manifest.RoleFallThrough, 0, "5-6", "")
	check(0, manifest.RoleTaken, 0, "", "")
	check(1, manifest.RoleFallThrough, 0, "9", "")
	check(1, manifest.RoleTaken, 0, "11", "")
	check(2, manifest.RoleFallThrough, 0, "", "13")
	check(2, manifest.RoleTaken, 0, "", "13")
	check(3, manifest.RoleCase, 0, "", "15")
	check(3, manifest.RoleCase, 1, "17-18", "")
	check(3, manifest.RoleDefault, 0, "", "")
	check(4, manifest.RoleLoopBody, 0, "21", "")
}

func TestElseIfTakenGuardsTheInnerIfLines(t *testing.T) {
	src := "package p\n\nfunc F(y, z bool) {\n\tif y {\n\t\ta()\n\t} else if z {\n\t\tb()\n\t}\n}\n"
	s := sitesOf(t, manifestOf(t, src), "F")
	if g := lineText(byRole(t, s[0], manifest.RoleTaken).Guarded); g != "6-7" {
		t.Fatalf("taken guarded %q", g)
	}
}

func TestAnEarlyExitMakesTheSkipSideGuardWhatFollows(t *testing.T) {
	src := `package p

func F(err error, y bool) error {
	if err != nil {
		return err
	}
	a()
	if y {
		b()
	}
	return nil
}

func G(err error, y bool) {
	if err != nil {
		a()
	}
	a()
	if y {
		b()
	}
}
`
	m := manifestOf(t, src)
	f := sitesOf(t, m, "F")
	taken := byRole(t, f[0], manifest.RoleTaken)
	if g := lineText(taken.Guarded); g != "7-9,11" {
		t.Errorf("taken guarded %q", g)
	}
	if g := lineText(byRole(t, f[0], manifest.RoleFallThrough).Guarded); g != "5" {
		t.Errorf("then guarded %q", g)
	}
	if f[1].Guard != taken.Branch {
		t.Errorf("second site guard %d, want %d", f[1].Guard, taken.Branch)
	}
	g := sitesOf(t, m, "G")
	if lineText(byRole(t, g[0], manifest.RoleTaken).Guarded) != "" || g[1].Guard != -1 {
		t.Errorf("a then block that does not leave extends: %+v", g)
	}
}

func TestContinueExtendsToTheRestOfTheLoopBody(t *testing.T) {
	src := `package p

func F(xs []int) {
	for _, x := range xs {
		if x < 0 {
			continue
		}
		a()
		if x > 5 {
			b()
		}
	}
	a()
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	taken := byRole(t, s[1], manifest.RoleTaken)
	if g := lineText(taken.Guarded); g != "8-10" {
		t.Errorf("taken guarded %q", g)
	}
	if s[2].Guard != taken.Branch {
		t.Errorf("guard %d, want %d", s[2].Guard, taken.Branch)
	}
}

func TestABreakInAClauseStopsAtTheClause(t *testing.T) {
	src := `package p

func F(x int, y bool) {
	switch x {
	case 1:
		if y {
			break
		}
		a()
	}
	b()
}

func G(x int) {
	switch x {
	case 1:
		break
	default:
		return
	}
	b()
}
`
	m := manifestOf(t, src)
	f := sitesOf(t, m, "F")
	if g := lineText(byRole(t, f[1], manifest.RoleTaken).Guarded); g != "9" {
		t.Errorf("if in clause: taken guarded %q", g)
	}
	if g := lineText(f[0].Outcomes[0].Guarded) + "|" + lineText(byRole(t, f[0], manifest.RoleDefault).Guarded); g != "6-7,9|" {
		t.Errorf("switch with an added default: %q", g)
	}
	g := sitesOf(t, m, "G")
	if got := lineText(g[0].Outcomes[0].Guarded); got != "17,21" {
		t.Errorf("a clause that breaks and a default that returns: %q", got)
	}
}

func TestALabelEndsTheGuardedRegion(t *testing.T) {
	src := `package p

func F(y bool) {
	if y {
		return
	}
	a()
L:
	b()
	goto L
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	if g := lineText(byRole(t, s[0], manifest.RoleTaken).Guarded); g != "7" {
		t.Fatalf("taken guarded %q", g)
	}
}

func TestBothSidesLeavingExtendsNothing(t *testing.T) {
	src := `package p

func F(xs []int, y bool) {
	for range xs {
		if y {
			continue
		} else {
			continue
		}
		a()
	}
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	for _, o := range s[1].Outcomes {
		if strings.Contains(lineText(o.Guarded), "10") || strings.Contains(lineText(o.Partly), "10") {
			t.Errorf("%v extends: %+v", o.Role, o)
		}
	}
}

func TestASwitchWhoseOtherClausesReturnGuardsWhatFollows(t *testing.T) {
	src := `package p

func F(x int, y bool) int {
	switch x {
	case 1:
		return 1
	case 2:
		return 2
	default:
		a()
	}
	if y {
		a()
	}
	return 0
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	d := byRole(t, s[0], manifest.RoleDefault)
	if g := lineText(d.Guarded); g != "10,12-13,15" {
		t.Errorf("default guarded %q", g)
	}
	if s[1].Guard != d.Branch {
		t.Errorf("guard %d, want %d", s[1].Guard, d.Branch)
	}
	for _, o := range s[0].Outcomes[:2] {
		if lineText(o.Guarded) == "" {
			t.Errorf("clause %+v has no lines", o)
		}
	}
}

type routineCase struct {
	ret  string
	body string
	want manifest.Routine
}

func TestRoutineOutcomes(t *testing.T) {
	const er, th = manifest.RoutineErrorReturn, manifest.RoutineThrowOnly
	e := "error"
	cases := []routineCase{
		{e, "err := g()\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil", er},
		{e, "err := g()\n\tif nil != err {\n\t\treturn err\n\t}\n\treturn nil", er},
		{e, "err := g()\n\tif (err != nil) {\n\t\treturn err\n\t}\n\treturn nil", er},
		{e, "err := g()\n\tif (err) != (nil) {\n\t\treturn (err)\n\t}\n\treturn nil", er},
		{e, "if err := g(); err != nil {\n\t\treturn err\n\t}\n\treturn nil", er},
		{e, "err := g()\n\tif err != nil {\n\t\treturn fmt.Errorf(\"x: %w\", err)\n\t}\n\treturn nil", er},
		{e, "err := g()\n\tif err != nil {\n\t\treturn wrap(err, \"x\")\n\t}\n\treturn nil", er},
		{"(any, int, error)", "err := g()\n\tif err != nil {\n\t\treturn nil, 0, err\n\t}\n\treturn nil, 0, nil", er},
		{"(T, string, *T, int, error)", "err := g()\n\tif err != nil {\n\t\treturn T{}, \"s\", nil, k, err\n\t}\n\treturn T{}, \"\", nil, 0, nil", er},
		{e, "err := g()\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn nil", th},
		{e, "err := g()\n\tif err != nil {\n\t\tpanic(fmt.Errorf(\"x: %w\", err))\n\t}\n\treturn nil", th},
		{"(error, error)", "err := g()\n\tif err != nil {\n\t\treturn cleanup(), err\n\t}\n\treturn nil, nil", 0},
		{"(T, error)", "err := g()\n\tif err != nil {\n\t\treturn T{k: 1}, err\n\t}\n\treturn T{}, nil", 0},
		{e, "err := g()\n\tif err != nil {\n\t\tlog.Println(err)\n\t\treturn err\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tif err != nil {\n\t\tlog.Fatal(err)\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tif err != nil {\n\t\treturn nil\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tother := g()\n\tif err != nil {\n\t\treturn other\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tif err == nil {\n\t\treturn err\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tif err != nil {\n\t\tpanic(\"x\")\n\t}\n\treturn nil", 0},
		{e, "var err *MyErr\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil", 0},
		// a second err in the block makes two statements
		{e, "err := g()\n\tif err != nil {\n\t\terr := g()\n\t\treturn err\n\t}\n\treturn nil", 0},
		{e, "err := g()\n\tif err != nil {\n\t\treturn err\n\t} else {\n\t\treturn nil\n\t}", er},
	}
	var b strings.Builder
	b.WriteString("package p\n\nimport (\n\t\"fmt\"\n\t\"log\"\n)\n\ntype T struct{ k int }\n\ntype MyErr struct{}\n\nfunc (*MyErr) Error() string { return \"\" }\n\nvar k = 1\n\nfunc g() error { return nil }\n\nfunc cleanup() error { return nil }\n\nfunc wrap(err error, s string) error { return err }\n\n")
	for i, c := range cases {
		fmt.Fprintf(&b, "func R%d() %s {\n\t%s\n}\n\n", i, c.ret, c.body)
	}
	m := manifestOf(t, b.String())
	for i, c := range cases {
		s := sitesOf(t, m, fmt.Sprintf("R%d", i))
		var st manifest.Site
		for _, x := range s {
			st = x
			break
		}
		if got := byRole(t, st, manifest.RoleFallThrough).Routine; got != c.want {
			t.Errorf("case %d (%q): routine %d, want %d", i, c.body, got, c.want)
		}
		if got := byRole(t, st, manifest.RoleTaken).Routine; got != 0 {
			t.Errorf("case %d: the else side is routine %d", i, got)
		}
	}
}

func TestRoutineNeedsTheErrorTypeNotAName(t *testing.T) {
	src := "package p\n\ntype error interface{ Error() int }\n\nfunc F(err error) error {\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n"
	st := sitesOf(t, manifestOf(t, src), "F")[0]
	if got := byRole(t, st, manifest.RoleFallThrough).Routine; got != 0 {
		t.Fatalf("a type that is named error is routine %d", got)
	}
}

func TestASelectWhoseOtherClausesReturnGuardsWhatFollows(t *testing.T) {
	src := `package p

func F(c, d chan int) {
	select {
	case <-c:
		return
	case <-d:
		a()
	}
	b()
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	if g := lineText(s[0].Outcomes[1].Guarded); g != "8,10" {
		t.Fatalf("second clause guarded %q", g)
	}
	if g := lineText(s[0].Outcomes[0].Guarded); g != "6" {
		t.Fatalf("first clause guarded %q", g)
	}
}

func TestLineRangesNameTheFileOfTheLines(t *testing.T) {
	a := Input{Name: "/p/a.go", Src: []byte("package p\n\ntype T struct{}\n")}
	b := Input{Name: "/p/b.go", Src: []byte("package p\n\nfunc (T) M(y bool) {\n\tif y {\n\t\ta()\n\t}\n}\n\nvar a func()\n")}
	m := weaveOne(t, Options{Path: "example.com/p"}, a, b).Manifest
	o := byRole(t, sitesOf(t, m, "M")[0], manifest.RoleFallThrough)
	if len(o.Guarded) != 1 || o.Guarded[0] != (manifest.LineRange{File: "b.go", First: 5, Last: 5}) {
		t.Fatalf("guarded %+v", o.Guarded)
	}
}

func TestLineRangesFollowALineDirective(t *testing.T) {
	src := "package p\n\nfunc A(y bool) {\n\tif y {\n\t\ta()\n\t}\n}\n\n//line gram.y:100\nfunc B(y bool) {\n\tif y {\n\t\ta()\n\t}\n}\n"
	m := manifestOf(t, src)
	if got := sitesOf(t, m, "A")[0].Outcomes[1].Guarded; len(got) != 1 || got[0].File != "p.go" || got[0].First != 5 {
		t.Errorf("A guarded %+v", got)
	}
	st := sitesOf(t, m, "B")[0]
	if st.Line != 101 {
		t.Errorf("B line %d", st.Line)
	}
	if got := st.Outcomes[1].Guarded; len(got) != 1 || got[0] != (manifest.LineRange{File: "gram.y", First: 102, Last: 102}) {
		t.Errorf("B guarded %+v", got)
	}
}

func TestABreakToTheSitesOwnLabelDoesNotLeave(t *testing.T) {
	src := `package p

func F(x int) {
L:
	switch {
	case x > 1:
		a()
		break L
	default:
		b()
	}
	c()
}
`
	s := sitesOf(t, manifestOf(t, src), "F")[0]
	for _, o := range s.Outcomes {
		if strings.Contains(lineText(o.Guarded), "12") || strings.Contains(lineText(o.Partly), "12") {
			t.Errorf("%v guards the line after the switch: %+v", o.Role, o)
		}
	}
}

func TestABreakInAnIfEndingAClauseDoesNotLeave(t *testing.T) {
	src := `package p

func F(ch chan int, n int) int {
	select {
	case v := <-ch:
		if v == 0 {
			break
		} else {
			return v
		}
	default:
		a()
	}
	b()
	return n
}
`
	s := sitesOf(t, manifestOf(t, src), "F")[0]
	for _, o := range s.Outcomes {
		if strings.Contains(lineText(o.Guarded), "14") || strings.Contains(lineText(o.Guarded), "15") {
			t.Errorf("%v guards what follows the select: %+v", o.Role, o)
		}
	}
}

func TestALabelledBreakOutOfAnOuterLoopLeaves(t *testing.T) {
	src := `package p

func F(xs []int, y bool) {
Outer:
	for range xs {
		if y {
			break Outer
		}
		a()
	}
}
`
	s := sitesOf(t, manifestOf(t, src), "F")
	if g := lineText(byRole(t, s[1], manifest.RoleTaken).Guarded); g != "9" {
		t.Fatalf("taken guarded %q", g)
	}
}

func TestAStringLiteralThatIsNotUTF8StaysAValidStringLiteralPart(t *testing.T) {
	src := "package p\n\nfunc F(s string) {\n\tif s == \"\\x89PNG\" {\n\t}\n\tswitch s {\n\tcase \"\\xff\", \"ok\":\n\t}\n}\n"
	sites := sitesOf(t, manifestOf(t, src), "F")
	want := []manifest.Part{{Kind: manifest.PartCode, Text: "s == "}, {Kind: manifest.PartStringLiteral, Text: "\uFFFDPNG"}}
	if got := sites[0].Condition; !slices.Equal(got, want) {
		t.Fatalf("condition %+v, want %+v", got, want)
	}
	label := sites[1].Outcomes[0].Label
	if len(label) < 1 || label[0].Kind != manifest.PartStringLiteral || label[0].Text != "\uFFFD" {
		t.Fatalf("label %+v", label)
	}
	for _, st := range sites {
		for _, p := range append(slices.Clone(st.Condition), st.Outcomes[0].Label...) {
			if !utf8.ValidString(p.Text) {
				t.Errorf("part %+v is not valid UTF-8", p)
			}
		}
	}
}
