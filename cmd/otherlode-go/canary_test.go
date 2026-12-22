package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The canaries check, on each Go release the tests run with, the compiler
// behaviour the weave depends on and the Go spec does not promise.

var rangeBody = regexp.MustCompile(`-range\d+$`)

var receiver = regexp.MustCompile(`^(\(\*[A-Za-z0-9_]+(\[\.\.\.\])?\)|[A-Z][A-Za-z0-9_]*(\[\.\.\.\])?)\.`)

// Inlining renames the closures in an inlined copy, so the names are
// compared with inlining off.
func TestCanaryClosureNamesMatchTheCompiler(t *testing.T) {
	dir := fixture(t, "canary")
	bom := filepath.Join(dir, "names", "bom.go")
	src, err := os.ReadFile(bom)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bom, append([]byte("\xef\xbb\xbf"), src...), 0o644); err != nil {
		t.Fatal(err)
	}
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/canary/names"}, "build", "-gcflags=example.com/canary/names=-l", "-o", "app", ".")
	col, url := newCollector(t)
	out := startApp(t, filepath.Join(dir, "app"), appEnv(url, "CANARY_WAIT=1"))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, locs, _ := hitsAfterFirstComplete(got)

	var compiler []string
	for _, line := range strings.Split(out.String(), "\n") {
		if n, ok := strings.CutPrefix(line, "name example.com/canary/names."); ok && !rangeBody.MatchString(n) {
			compiler = append(compiler, receiver.ReplaceAllString(n, ""))
		}
	}
	var woven []string
	for k := range locs {
		if k.method != "rec" {
			woven = append(woven, k.method)
		}
	}
	slices.Sort(compiler)
	compiler = slices.Compact(compiler)
	slices.Sort(woven)
	if !slices.Equal(compiler, woven) {
		t.Fatalf("names differ\ncompiler: %q\nwoven:    %q", compiler, woven)
	}
	for k := range locs {
		if hits[k] == 0 {
			t.Errorf("%v has no hits", k)
		}
	}
}

func initLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "init ") {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestCanaryInitOrderAndNoInitInMain(t *testing.T) {
	dir := fixture(t, "canary")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/canary"}, "build", "-o", "woven", ".")
	if out, err := runIn(dir, goEnv(), "go", "build", "-o", "plain", "."); err != nil {
		t.Fatalf("plain build: %v\n%s", err, out)
	}
	woven, err := runIn(dir, []string{"OTHERLODE_ENABLED=false"}, "./woven")
	if err != nil {
		t.Fatal(err, woven)
	}
	plain, err := runIn(dir, []string{"OTHERLODE_ENABLED=false"}, "./plain")
	if err != nil {
		t.Fatal(err, plain)
	}
	if w, p := initLines(woven), initLines(plain); !slices.Equal(w, p) || len(w) != 8 {
		t.Fatalf("init order\nwoven: %q\nplain: %q", w, p)
	}
	for _, bin := range []string{"woven", "plain"} {
		nm, err := exec.Command("go", "tool", "nm", filepath.Join(dir, bin)).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(nm))
		}
		if regexp.MustCompile(`(?m) main\.init(\.\d+)?$`).Match(nm) {
			t.Errorf("%s has an init function in main", bin)
		}
	}
}

func TestCanaryCacheKeyCoversRules(t *testing.T) {
	dir := fixture(t, "basic")
	classes := func(rule string) []string {
		buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + rule}, "build", "-o", "app", ".")
		col, url := newCollector(t)
		startApp(t, filepath.Join(dir, "app"), appEnv(url))
		got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
		_, locs, _ := hitsAfterFirstComplete(got)
		var out []string
		for k := range locs {
			out = append(out, k.class)
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	if got := classes("example.com/basic/shop"); slices.Contains(got, "example.com/basic/main.go") {
		t.Fatalf("shop only: %q", got)
	}
	if got := classes("example.com/basic"); !slices.Contains(got, "example.com/basic/main.go") {
		t.Fatalf("whole module: %q", got)
	}
	if got := classes("example.com/basic/shop"); slices.Contains(got, "example.com/basic/main.go") {
		t.Fatalf("shop only again: %q", got)
	}
}

func TestCanaryCacheKeyCoversTheExcludeRules(t *testing.T) {
	dir := fixture(t, "basic")
	counted := func(exclude string) bool {
		buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic", "OTHERLODE_EXCLUDE_PACKAGES=" + exclude}, "build", "-o", "app", ".")
		col, url := newCollector(t)
		startApp(t, filepath.Join(dir, "app"), appEnv(url))
		got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
		_, locs, _ := hitsAfterFirstComplete(got)
		for k := range locs {
			if k.class == "example.com/basic/shop.Service" {
				return true
			}
		}
		return false
	}
	if counted("example.com/basic/shop") {
		t.Fatal("shop counted while excluded")
	}
	if !counted("") {
		t.Fatal("shop not counted once no rule excludes it")
	}
	if counted("example.com/basic/shop") {
		t.Fatal("shop counted while excluded again")
	}
}

func TestCanaryCacheKeyCoversTheToolBinary(t *testing.T) {
	other := filepath.Join(t.TempDir(), "otherlode-go")
	cmd := exec.Command("go", "build", "-ldflags=-s", "-o", other, ".")
	cmd.Env = goEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	compile, err := exec.Command("go", "env", "GOTOOLDIR").Output()
	if err != nil {
		t.Fatal(err)
	}
	compilePath := filepath.Join(strings.TrimSpace(string(compile)), "compile")
	line := func(tool string) string {
		out, err := runIn(".", goEnv("OTHERLODE_INCLUDE_PACKAGES=x"), tool, compilePath, "-V=full")
		if err != nil {
			t.Fatal(err, out)
		}
		return out
	}
	a, b := line(toolBin), line(other)
	if a == b || !strings.Contains(a, " otherlode-go=") {
		t.Fatalf("lines %q %q", a, b)
	}
	c, err := runIn(".", goEnv("OTHERLODE_INCLUDE_PACKAGES=y"), toolBin, compilePath, "-V=full")
	if err != nil || c == a {
		t.Fatalf("rules not in the line: %q %q", a, c)
	}
}

var inittraceLine = regexp.MustCompile(`(?m)^init (\S+) @`)

func inittraceOrder(out string) []string {
	var pkgs []string
	for _, m := range inittraceLine.FindAllStringSubmatch(out, -1) {
		pkgs = append(pkgs, m[1])
	}
	return pkgs
}

func TestCanaryMuxLeavesTheInitOrderOfTheApplication(t *testing.T) {
	dir := fixture(t, "muxorder")
	rule := "OTHERLODE_INCLUDE_PACKAGES=example.com/muxorder,a.example/one,b.example/two,github.com/aaa/pre,github.com/zzz/post,github.com/gorilla/zz,go.a/x,go.z/x"
	asm := "-gcflags=github.com/gorilla/mux=-S"
	wovenTask := muxInitTask(t, buildWith(t, dir, []string{rule}, "build", asm, "-o", "woven", "."))
	out, err := runIn(dir, goEnv(), "go", "build", asm, "-o", "plain", ".")
	if err != nil {
		t.Fatalf("plain build: %v\n%s", err, out)
	}
	plainTask := muxInitTask(t, out)
	if wovenTask.size != 16 || plainTask.size != 8 || len(plainTask.rels) == 0 || !slices.Equal(wovenTask.rels, plainTask.rels) {
		t.Fatalf("mux init task\nwoven: %+v\nplain: %+v", wovenTask, plainTask)
	}
	run := func(bin string) (string, []string) {
		cmd := exec.Command("./" + bin)
		cmd.Dir, cmd.Env = dir, append(goEnv(), "OTHERLODE_ENABLED=false", "GODEBUG=inittrace=1")
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err, stderr.String())
		}
		return stdout.String(), inittraceOrder(stderr.String())
	}
	wOut, wTrace := run("woven")
	pOut, pTrace := run("plain")
	if w, p := initLines(wOut), initLines(pOut); !slices.Equal(w, p) || len(w) != 8 {
		t.Fatalf("init order\nwoven: %q\nplain: %q", w, p)
	}
	own := func(p string) bool { return strings.HasPrefix(p, "go.otherlode.dev/") || p == "github.com/gorilla/mux" }
	var extra, kept []string
	for _, p := range wTrace {
		if own(p) {
			extra = append(extra, p)
		} else {
			kept = append(kept, p)
		}
	}
	var plainKept []string
	for _, p := range pTrace {
		if !own(p) {
			plainKept = append(plainKept, p)
		}
	}
	if !slices.Equal(kept, plainKept) {
		t.Fatalf("inittrace order\nwoven: %q\nplain: %q", kept, plainKept)
	}
	if want := []string{"github.com/gorilla/mux", "go.otherlode.dev/go/otherlode"}; !slices.Equal(extra, want) {
		t.Fatalf("init lines only the woven build has: %q, want %q", extra, want)
	}
	if slices.Contains(pTrace, "github.com/gorilla/mux") {
		t.Fatalf("plain inittrace has mux: %q", pTrace)
	}
}

func TestCanaryGrpcLeavesTheInitOrderOfTheApplication(t *testing.T) {
	dir := fixture(t, "grpcorder")
	rule := "OTHERLODE_INCLUDE_PACKAGES=example.com/grpcorder,a.example/one,b.example/two,github.com/aaa/pre,github.com/zzz/post,google.golang.org/grpcz,go.a/x,go.z/x"
	asm := "-gcflags=google.golang.org/grpc=-S"
	task := func(out string) initTask { return initTaskOf(t, out, "google.golang.org/grpc") }
	wovenTask := task(buildWith(t, dir, []string{rule}, "build", asm, "-o", "woven", "."))
	out, err := runIn(dir, goEnv(), "go", "build", asm, "-o", "plain", ".")
	if err != nil {
		t.Fatalf("plain build: %v\n%s", err, out)
	}
	plainTask := task(out)
	if wovenTask.size != plainTask.size || plainTask.size == 0 || len(plainTask.rels) == 0 || !slices.Equal(wovenTask.rels, plainTask.rels) {
		t.Fatalf("grpc init task\nwoven: %+v\nplain: %+v", wovenTask, plainTask)
	}
	run := func(bin string) (string, []string) {
		cmd := exec.Command("./" + bin)
		cmd.Dir, cmd.Env = dir, append(goEnv(), "OTHERLODE_ENABLED=false", "GODEBUG=inittrace=1")
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			t.Fatal(err, stderr.String())
		}
		return stdout.String(), inittraceOrder(stderr.String())
	}
	wOut, wTrace := run("woven")
	pOut, pTrace := run("plain")
	if w, p := initLines(wOut), initLines(pOut); !slices.Equal(w, p) || len(w) != 8 {
		t.Fatalf("init order\nwoven: %q\nplain: %q", w, p)
	}
	own := func(p string) bool { return strings.HasPrefix(p, "go.otherlode.dev/") }
	var extra, kept []string
	for _, p := range wTrace {
		if own(p) {
			extra = append(extra, p)
		} else {
			kept = append(kept, p)
		}
	}
	var plainKept []string
	for _, p := range pTrace {
		if !own(p) {
			plainKept = append(plainKept, p)
		}
	}
	if !slices.Equal(kept, plainKept) {
		t.Fatalf("inittrace order\nwoven: %q\nplain: %q", kept, plainKept)
	}
	if want := []string{"go.otherlode.dev/go/otherlode"}; !slices.Equal(extra, want) {
		t.Fatalf("init lines only the woven build has: %q, want %q", extra, want)
	}
}

type initTask struct {
	size int
	rels []string
}

func muxInitTask(t *testing.T, asm string) initTask {
	t.Helper()
	return initTaskOf(t, asm, "github.com/gorilla/mux")
}

func initTaskOf(t *testing.T, asm, pkg string) initTask {
	t.Helper()
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(pkg) + `\.\.inittask S[A-Z]+ size=(\d+)`).FindStringSubmatchIndex(asm)
	if m == nil {
		t.Fatalf("no %s init task in the compiler's output:\n%.2000s", pkg, asm)
	}
	var task initTask
	task.size, _ = strconv.Atoi(asm[m[2]:m[3]])
	for _, l := range strings.Split(asm[m[1]:], "\n")[1:] {
		if !strings.HasPrefix(l, "\t") {
			break
		}
		if f := strings.Fields(l); len(f) > 0 && f[0] == "rel" && strings.Contains(l, "t=R_INITORDER") {
			task.rels = append(task.rels, strings.Join(f[1:], " "))
		}
	}
	return task
}
