package weave

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

var roleNames = map[manifest.Role]string{
	manifest.RoleFallThrough: "FALL_THROUGH",
	manifest.RoleTaken:       "TAKEN",
	manifest.RoleCase:        "CASE",
	manifest.RoleDefault:     "DEFAULT",
	manifest.RoleLoopBody:    "LOOP_BODY",
}

func render(ps []manifest.Part) string {
	var b strings.Builder
	for _, p := range ps {
		switch p.Kind {
		case manifest.PartCode:
			b.WriteString(p.Text)
		case manifest.PartStringLiteral:
			b.WriteString("{s:" + p.Text + "}")
		case manifest.PartPlaceholder:
			b.WriteString("{f}")
		}
	}
	return b.String()
}

func shape(st manifest.Site) string {
	var outs []string
	for _, o := range st.Outcomes {
		s := roleNames[o.Role]
		if o.Label != nil {
			s += "(" + render(o.Label) + ")"
		}
		outs = append(outs, s)
	}
	return fmt.Sprintf("L%d [%s]", st.Line, strings.Join(outs, " "))
}

func sitesOf(t *testing.T, m *manifest.Package, method string) []manifest.Site {
	t.Helper()
	for _, c := range m.Classes {
		for _, p := range c.Probes {
			if p.Method == method {
				return p.Sites
			}
		}
	}
	t.Fatalf("no method %s in %v", method, names(m))
	return nil
}

const decls = "\nvar a, b, c func()\n"

func shapes(t *testing.T, src, method string) []string {
	t.Helper()
	src += decls
	m := weaveOne(t, Options{Path: "example.com/p", ScopedRanges: true}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
	var out []string
	for _, st := range sitesOf(t, m, method) {
		out = append(out, shape(st))
	}
	return out
}

func wantShapes(t *testing.T, src, method string, want ...string) {
	t.Helper()
	if got := shapes(t, src, method); !slices.Equal(got, want) {
		t.Fatalf("sites of %s:\n got %q\nwant %q", method, got, want)
	}
}

func woven(t *testing.T, o Options, src string) string {
	t.Helper()
	o.Path = "example.com/p"
	got := string(weaveOne(t, o, Input{Name: "/p/p.go", Src: []byte(src + decls)}).Files[0])
	return strings.TrimSuffix(strings.TrimPrefix(got, "//line /p/p.go:1\n"), decls)
}

func TestIfCountsBothSides(t *testing.T) {
	src := `package p

func F(y bool) {
	if y {
		a()
	}
	if y {
		a()
	} else {
		b()
	}
	if y {
		a()
	} else if !y {
		b()
	}
}
`
	want := `package p

func F(y bool) {otherlode_c[0]++;
	if y {otherlode_c[1]++;
		a()
	} else {otherlode_c[2]++;}
	if y {otherlode_c[3]++;
		a()
	} else {otherlode_c[4]++;
		b()
	}
	if y {otherlode_c[5]++;
		a()
	} else {otherlode_c[6]++;if !y {otherlode_c[7]++;
		b()
	} else {otherlode_c[8]++;}}
}
`
	if got := woven(t, Options{}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
	wantShapes(t, src, "F", "L4 [TAKEN FALL_THROUGH]", "L7 [TAKEN FALL_THROUGH]", "L12 [TAKEN FALL_THROUGH]", "L14 [TAKEN FALL_THROUGH]")
}

func TestRaceBuildCountsOutcomesThroughTheHelper(t *testing.T) {
	src := "package p\n\nfunc F(y bool) {\n\tif y {\n\t}\n}\n"
	want := "package p\n\nfunc F(y bool) {otherlode_h(0);\n\tif y {otherlode_h(1);\n\t} else {otherlode_h(2);}\n}\n"
	if got := woven(t, Options{Race: true}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
}

func TestEditsAtOneOffsetGoInnermostFirst(t *testing.T) {
	src := `package p

func Chain(a, b, c bool) {
	if a {
	} else if b {
	} else if c {
	}
}

func Tight(v int, a, b bool) {
	switch v { case 1: if a {} else if b {}}
	switch v {case 2:}
	switch v {}
}
`
	want := `package p

func Chain(a, b, c bool) {otherlode_c[0]++;
	if a {otherlode_c[1]++;
	} else {otherlode_c[2]++;if b {otherlode_c[3]++;
	} else {otherlode_c[4]++;if c {otherlode_c[5]++;
	} else {otherlode_c[6]++;}}}
}

func Tight(v int, a, b bool) {otherlode_c[7]++;
	switch v { case 1:otherlode_c[8]++; if a {otherlode_c[10]++;} else {otherlode_c[11]++;if b {otherlode_c[12]++;} else {otherlode_c[13]++;}};default:otherlode_c[9]++;}
	switch v {case 2:otherlode_c[14]++;;default:otherlode_c[15]++;}
	switch v {default:otherlode_c[16]++;}
}
`
	got := woven(t, Options{}, src)
	if got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
}

func TestSwitchCountsEachClause(t *testing.T) {
	src := `package p

func F(x int) {
	switch x {
	case 1, 2:
		a()
	case 3:
		a()
		fallthrough
	case 4:
		b()
	default:
		c()
	}
	switch x {
	case 1:
		a()
	}
	switch {
	case x > 1 && x < 5:
		a()
	}
}
`
	want := `package p

func F(x int) {otherlode_c[0]++;
	switch x {
	case 1, 2:otherlode_c[1]++;
		a()
	case 3:otherlode_c[2]++;
		a()
		fallthrough
	case 4:otherlode_c[3]++;
		b()
	default:otherlode_c[4]++;
		c()
	}
	switch x {
	case 1:otherlode_c[5]++;
		a()
	;default:otherlode_c[6]++;}
	switch {
	case x > 1 && x < 5:otherlode_c[7]++;
		a()
	;default:otherlode_c[8]++;}
}
`
	if got := woven(t, Options{}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
	wantShapes(t, src, "F",
		"L4 [CASE(1, 2) CASE(3) CASE(4) DEFAULT]",
		"L15 [CASE(1) DEFAULT]",
		"L19 [CASE(x > 1 && x < 5) DEFAULT]")
}

func TestTypeSwitchCountsEachClause(t *testing.T) {
	src := `package p

func F(x any) {
	switch v := x.(type) {
	case int, string:
		_ = v
	case nil:
	}
	switch x.(type) {
	default:
	}
}
`
	want := `package p

func F(x any) {otherlode_c[0]++;
	switch v := x.(type) {
	case int, string:otherlode_c[1]++;
		_ = v
	case nil:otherlode_c[2]++;
	;default:otherlode_c[3]++;}
	switch x.(type) {
	default:otherlode_c[4]++;
	}
}
`
	if got := woven(t, Options{}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
	wantShapes(t, src, "F", "L4 [CASE(int, string) CASE(nil) DEFAULT]", "L9 [DEFAULT]")
}

func TestSelectCountsEachCommunicationAndNeverAddsADefault(t *testing.T) {
	src := `package p

func F(c chan int, d chan<- int) {
	select {
	case v := <-c:
		_ = v
	case d <- 1:
	}
	select {
	case <-c:
	default:
	}
	select {}
}
`
	want := `package p

func F(c chan int, d chan<- int) {otherlode_c[0]++;
	select {
	case v := <-c:otherlode_c[1]++;
		_ = v
	case d <- 1:otherlode_c[2]++;
	}
	select {
	case <-c:otherlode_c[3]++;
	default:otherlode_c[4]++;
	}
	select {}
}
`
	if got := woven(t, Options{}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
	wantShapes(t, src, "F", "L4 [CASE(v := <-c) CASE(d <- 1)]", "L9 [CASE(<-c) DEFAULT]")
}

func TestLoopsCountTheirBody(t *testing.T) {
	src := `package p

func seq(yield func(int) bool) {}

func F(n int, xs []int, m map[int]int, c chan int, y bool) {
	for i := 0; i < n; i++ {
		a()
	}
	for y {
		a()
	}
	for {
		a()
	}
	for true {
		a()
	}
	for range xs {
	}
	for k := range m {
		_ = k
	}
	for v := range c {
		_ = v
	}
	for i := range 3 {
		_ = i
	}
	for i := range n {
		_ = i
	}
	for x := range seq {
		_ = x
	}
}
`
	want := `package p

func seq(yield func(int) bool) {otherlode_c[0]++;}

func F(n int, xs []int, m map[int]int, c chan int, y bool) {otherlode_c[1]++;
	for i := 0; i < n; i++ {otherlode_c[2]++;
		a()
	}
	for y {otherlode_c[3]++;
		a()
	}
	for {
		a()
	}
	for true {
		a()
	}
	for range xs {otherlode_c[4]++;
	}
	for k := range m {otherlode_c[5]++;
		_ = k
	}
	for v := range c {otherlode_c[6]++;
		_ = v
	}
	for i := range 3 {otherlode_c[7]++;
		_ = i
	}
	for i := range n {otherlode_c[8]++;
		_ = i
	}
	for x := range seq {otherlode_c[9]++;
		_ = x
	}
}
`
	if got := woven(t, Options{}, src); got != want {
		t.Fatalf("woven:\n%s\nwant:\n%s", got, want)
	}
	wantShapes(t, src, "F", "L6 [LOOP_BODY]", "L9 [LOOP_BODY]", "L18 [LOOP_BODY]", "L20 [LOOP_BODY]", "L23 [LOOP_BODY]", "L26 [LOOP_BODY]", "L29 [LOOP_BODY]", "L32 [LOOP_BODY]")
}

func TestRangeOverFuncKeepsClosureNamesAndCountsInTheBody(t *testing.T) {
	src := `package p

func seq(yield func(int) bool) {}

func F(y bool) {
	for x := range seq {
		_ = x
		if y {
			func() {
				if y {
				}
			}()
		}
	}
	func() {}()
}
`
	for _, scoped := range []bool{false, true} {
		m := weaveOne(t, Options{Path: "example.com/p", ScopedRanges: scoped}, Input{Name: "/p/p.go", Src: []byte(src)}).Manifest
		wantNames := []string{"seq", "F", "F.func1", "F.func2"}
		inner := "F.func1"
		if scoped {
			wantNames = []string{"seq", "F", "F-range1.1", "F.func1"}
			inner = "F-range1.1"
		}
		var got []string
		for _, c := range m.Classes {
			for _, p := range c.Probes {
				got = append(got, p.Method)
			}
		}
		if !slices.Equal(got, wantNames) {
			t.Fatalf("scoped=%v names %v, want %v", scoped, got, wantNames)
		}
		var f []string
		for _, st := range sitesOf(t, m, "F") {
			f = append(f, shape(st))
		}
		if want := []string{"L6 [LOOP_BODY]", "L8 [TAKEN FALL_THROUGH]"}; !slices.Equal(f, want) {
			t.Errorf("scoped=%v F sites %q, want %q", scoped, f, want)
		}
		var in []string
		for _, st := range sitesOf(t, m, inner) {
			in = append(in, shape(st))
		}
		if want := []string{"L10 [TAKEN FALL_THROUGH]"}; !slices.Equal(in, want) {
			t.Errorf("scoped=%v %s sites %q, want %q", scoped, inner, in, want)
		}
	}
}

func TestConstantConditionsHaveNoSite(t *testing.T) {
	src := `package p

import "runtime"

const debug = false

var y bool

func x() int { return 1 }

func F() {
	if false {
		a()
	}
	if debug {
		a()
	} else {
		b()
	}
	if runtime.GOOS == "plan9" {
		a()
	}
	if x() > 0 && false {
		a()
	}
	if x() > 0 || true {
		a()
	}
	switch "linux" {
	case "linux":
		a()
	}
	for false {
		a()
	}
	for x() > 0 && false {
		a()
	}
}

func G() {
	if x() > 0 && y {
		a()
	}
}
`
	wantShapes(t, src, "F")
	wantShapes(t, src, "G", "L42 [TAKEN FALL_THROUGH]")
}

func TestTheLiveArmOfAConstantIfKeepsItsSites(t *testing.T) {
	src := `package p

const debug = true

func F(y bool) {
	if debug {
		if y {
		}
	} else {
		if y {
		}
	}
}
`
	wantShapes(t, src, "F", "L7 [TAKEN FALL_THROUGH]")
}

func TestNoSiteInCodeTheCompilerDrops(t *testing.T) {
	src := `package p

func F(y bool) {
	return
	if y {
	}
	for y {
	}
}

func G(y bool) {
	goto L
	if y {
	}
L:
	if y {
	}
}
`
	wantShapes(t, src, "F")
	wantShapes(t, src, "G", "L13 [TAKEN FALL_THROUGH]", "L16 [TAKEN FALL_THROUGH]")
}
