package weave

import (
	"bytes"
	"fmt"
	"go/importer"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/manifest"
)

const countFixture = `package main

import (
	"errors"
	"fmt"
	"os"
	"sync"
)

func seq(yield func(int) bool) {
	for i := 0; i < 3; i++ {
		if !yield(i) {
			return
		}
	}
}

func ifs() {
	for i := 0; i < 4; i++ {
		if i%2 == 0 {
			fmt.Println("even", i)
		} else if i == 3 {
			fmt.Println("three")
		}
	}
	if len(os.Args) > 5 {
		fmt.Println("many")
	}
}

func sw(x int) {
	switch x {
	case 1, 2:
		fmt.Println("one or two")
	case 3:
		fmt.Println("three")
		fallthrough
	case 4:
		fmt.Println("four")
	default:
		fmt.Println("other")
	}
}

func swNoDefault(x int) {
	switch x {
	case 1:
		fmt.Println("one")
	}
}

func tagless(x int) {
	switch {
	case x > 2:
		fmt.Println("big")
	case x > 0:
		fmt.Println("small")
	}
}

func tsw(v any) {
	switch t := v.(type) {
	case int:
		fmt.Println("int", t)
	case string, bool:
		fmt.Println("string or bool")
	}
}

func sel() {
	a := make(chan int, 1)
	b := make(chan int, 1)
	a <- 1
	select {
	case v := <-a:
		fmt.Println("a", v)
	case <-b:
		fmt.Println("b")
	}
	select {
	case <-b:
		fmt.Println("b")
	default:
		fmt.Println("none")
	}
	b <- 2
	select {
	case <-b:
		fmt.Println("b again")
	default:
		fmt.Println("none again")
	}
	done := make(chan struct{})
	close(done)
	for i := 0; i < 3; i++ {
		select {
		case <-done:
		}
	}
}

func loops() {
	for i := 0; i < 3; i++ {
	}
	for i := 0; i < 0; i++ {
		fmt.Println("never")
	}
	for range []int{1, 2} {
	}
	m := map[string]int{"a": 1, "b": 2}
	for k := range m {
		_ = k
	}
	c := make(chan int, 3)
	c <- 1
	c <- 2
	c <- 3
	close(c)
	for v := range c {
		_ = v
	}
	for i := range 4 {
		_ = i
	}
	for x := range seq {
		_ = x
	}
	n := 0
	for n < 2 {
		n++
	}
	for {
		break
	}
	for true {
		break
	}
}

func panicky(v int) {
	defer func() { recover() }()
	if v == 0 {
		fmt.Println("zero")
	} else if 10/(v-1) > 1 {
		fmt.Println("big")
	}
}

func step(fail bool) error {
	if fail {
		return errors.New("boom")
	}
	return nil
}

func work(fail bool) error {
	err := step(fail)
	if err != nil {
		return fmt.Errorf("work: %w", err)
	}
	return nil
}

func par() {
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for g := 0; g < 2; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if i%2 == 0 {
					mu.Lock()
					total++
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	fmt.Println("total", total)
}

func run() {
	ifs()
	sw(1)
	sw(2)
	sw(3)
	sw(4)
	sw(9)
	swNoDefault(1)
	swNoDefault(1)
	swNoDefault(5)
	tagless(3)
	tagless(1)
	tagless(0)
	tsw(1)
	tsw("s")
	tsw(true)
	tsw(1.5)
	sel()
	loops()
	panicky(1)
	for _, fail := range []bool{false, true, true} {
		if err := work(fail); err != nil {
			fmt.Println(err)
		}
	}
	par()
}

func panicRun() {
	var m map[string]int
	if len(os.Args) > 0 {
		m["x"] = 1
	}
}
`

var wantCounts = map[string]uint64{
	"seq#0 LOOP_BODY": 3, "seq#1 TAKEN": 3, "seq#1 FALL_THROUGH": 0,
	"ifs#0 LOOP_BODY": 4,
	"ifs#1 TAKEN":     2, "ifs#1 FALL_THROUGH": 2,
	"ifs#2 TAKEN": 1, "ifs#2 FALL_THROUGH": 1,
	"ifs#3 TAKEN": 1, "ifs#3 FALL_THROUGH": 0,
	"sw#0 CASE(1, 2)": 2, "sw#0 CASE(3)": 1, "sw#0 CASE(4)": 2, "sw#0 DEFAULT": 1,
	"swNoDefault#0 CASE(1)": 2, "swNoDefault#0 DEFAULT": 1,
	"tagless#0 CASE(x > 2)": 1, "tagless#0 CASE(x > 0)": 1, "tagless#0 DEFAULT": 1,
	"tsw#0 CASE(int)": 1, "tsw#0 CASE(string, bool)": 2, "tsw#0 DEFAULT": 1,
	"sel#0 CASE(v := <-a)": 1, "sel#0 CASE(<-b)": 0,
	"sel#1 CASE(<-b)": 0, "sel#1 DEFAULT": 1,
	"sel#2 CASE(<-b)": 1, "sel#2 DEFAULT": 0,
	"sel#3 LOOP_BODY": 3, "sel#4 CASE(<-done)": 3,
	"loops#0 LOOP_BODY": 3, "loops#1 LOOP_BODY": 0, "loops#2 LOOP_BODY": 2, "loops#3 LOOP_BODY": 2,
	"loops#4 LOOP_BODY": 3, "loops#5 LOOP_BODY": 4, "loops#6 LOOP_BODY": 3, "loops#7 LOOP_BODY": 2,
	"panicky#0 TAKEN": 1, "panicky#0 FALL_THROUGH": 0, "panicky#1 TAKEN": 0, "panicky#1 FALL_THROUGH": 0,
	"step#0 TAKEN": 1, "step#0 FALL_THROUGH": 2,
	"work#0 TAKEN": 1, "work#0 FALL_THROUGH": 2,
	"run#0 LOOP_BODY": 3, "run#1 TAKEN": 1, "run#1 FALL_THROUGH": 2,
}

const plainHarness = "package main\n\nimport \"os\"\n\nfunc main() {\n\tif len(os.Args) > 1 {\n\t\tpanicRun()\n\t\treturn\n\t}\n\trun()\n}\n"

const dumpHarness = "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc main() {\n\tif len(os.Args) > 1 {\n\t\tpanicRun()\n\t\treturn\n\t}\n\trun()\n\tfor i, v := range otherlode_c {\n\t\tfmt.Fprintf(os.Stderr, \"otherlode_c %d %d\\n\", i, v)\n\t}\n}\n"

func goCmd(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local", "GOFLAGS=", "GOWORK=off", "GOPROXY=off")
	return cmd
}

func minorRelease() int {
	v := strings.TrimPrefix(runtime.Version(), "go")
	n, _ := strconv.Atoi(strings.SplitN(v, ".", 3)[1])
	return n
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = fmt.Sprintf("module fx\n\ngo 1.%d\n", minorRelease())
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func buildIn(t *testing.T, dir string, flags ...string) string {
	t.Helper()
	bin := filepath.Join(dir, "app")
	cmd := goCmd(t, dir, append(append([]string{"build"}, flags...), "-o", bin, ".")...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build %v: %v\n%s", flags, err, out)
	}
	return bin
}

func runApp(t *testing.T, bin string, args ...string) (stdout, stderr string) {
	t.Helper()
	var so, se bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &so, &se
	if err := cmd.Run(); err != nil && len(args) == 0 {
		t.Fatalf("run: %v\n%s", err, se.String())
	}
	return so.String(), se.String()
}

func wovenModule(t *testing.T, opts Options, srcPath string) (dir string, m *manifest.Package) {
	t.Helper()
	fset := token.NewFileSet()
	opts.Path = "fx"
	opts.Fset = fset
	opts.Importer = importer.ForCompiler(fset, "gc", nil)
	opts.ScopedRanges = minorRelease() >= 27
	opts.GoVersion = fmt.Sprintf("go1.%d", minorRelease())
	res, err := Weave([]Input{{Name: srcPath, Src: []byte(countFixture)}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	dir = writeModule(t, map[string]string{"fixture.go": string(res.Files[0]), "otherlode_gen.go": string(res.Gen), "main.go": dumpHarness})
	return dir, res.Manifest
}

func outcomeKey(site int, st manifest.Site, o manifest.Outcome, method string) string {
	s := fmt.Sprintf("%s#%d %s", method, site, roleNames[o.Role])
	if o.Label != nil {
		s += "(" + render(o.Label) + ")"
	}
	return s
}

func readCounters(t *testing.T, stderr string) []uint64 {
	t.Helper()
	var out []uint64
	for _, l := range strings.Split(stderr, "\n") {
		var i int
		var v uint64
		if n, _ := fmt.Sscanf(l, "otherlode_c %d %d", &i, &v); n == 2 {
			if i != len(out) {
				t.Fatalf("counter %d out of order", i)
			}
			out = append(out, v)
		}
	}
	return out
}

func checkCounts(t *testing.T, m *manifest.Package, counters []uint64) {
	t.Helper()
	if len(counters) != m.Counters {
		t.Fatalf("%d counters printed, manifest has %d", len(counters), m.Counters)
	}
	got := map[string]uint64{}
	methods := map[string]bool{}
	for k := range wantCounts {
		methods[strings.SplitN(k, "#", 2)[0]] = true
	}
	for _, c := range m.Classes {
		for _, p := range c.Probes {
			if !methods[p.Method] {
				continue
			}
			for si, st := range p.Sites {
				for _, o := range st.Outcomes {
					got[outcomeKey(si, st, o, p.Method)] = counters[o.Counter]
				}
			}
		}
	}
	for k, want := range wantCounts {
		if g, ok := got[k]; !ok || g != want {
			t.Errorf("%s = %d (present %v), want %d", k, g, ok, want)
		}
	}
	for k, g := range got {
		if _, ok := wantCounts[k]; !ok {
			t.Errorf("unexpected outcome %s = %d", k, g)
		}
	}
}

var fixtureLine = regexp.MustCompile(`fixture\.go:\d+`)

func TestCountsOnTheRealCompiler(t *testing.T) {
	plainDir := writeModule(t, map[string]string{"fixture.go": countFixture, "main.go": plainHarness})
	srcPath := filepath.Join(plainDir, "fixture.go")
	wantOut, _ := runApp(t, buildIn(t, plainDir))
	_, wantPanic := runApp(t, filepath.Join(plainDir, "app"), "panic")
	wantLines := fixtureLine.FindAllString(wantPanic, -1)
	if len(wantLines) == 0 {
		t.Fatalf("no fixture line in the unwoven panic:\n%s", wantPanic)
	}
	for _, c := range []struct {
		name  string
		opts  Options
		flags []string
	}{
		{"plain", Options{}, nil},
		{"race", Options{Race: true}, []string{"-race"}},
		{"noinline", Options{}, []string{"-gcflags=all=-l"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, m := wovenModule(t, c.opts, srcPath)
			bin := buildIn(t, dir, c.flags...)
			out, errOut := runApp(t, bin)
			if out != wantOut {
				t.Fatalf("output differs:\n%s\nwant:\n%s", out, wantOut)
			}
			if strings.Contains(errOut, "DATA RACE") {
				t.Fatalf("race report:\n%s", errOut)
			}
			checkCounts(t, m, readCounters(t, errOut))
			_, perr := runApp(t, bin, "panic")
			if got := fixtureLine.FindAllString(perr, -1); strings.Join(got, ",") != strings.Join(wantLines, ",") {
				t.Fatalf("panic lines %v, want %v:\n%s", got, wantLines, perr)
			}
		})
	}
}

func TestGoRunRaceReportsNoRaceOnTheFixture(t *testing.T) {
	plainDir := writeModule(t, map[string]string{"fixture.go": countFixture, "main.go": plainHarness})
	dir, _ := wovenModule(t, Options{Race: true}, filepath.Join(plainDir, "fixture.go"))
	cmd := goCmd(t, dir, "run", "-race", ".")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.Contains(string(out), "DATA RACE") {
		t.Fatalf("go run -race: %v\n%s", err, out)
	}
}
