package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime/pprof"
	"testing"
	"time"
)

func writeProfile(t *testing.T, path string) {
	t.Helper()
	var prof bytes.Buffer
	if err := pprof.StartCPUProfile(&prof); err != nil {
		t.Fatalf("cpu profiling is busy: %v", err)
	}
	for start := time.Now(); time.Since(start) < 200*time.Millisecond; {
		_ = len(prof.String())
	}
	pprof.StopCPUProfile()
	if err := os.WriteFile(path, prof.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

const secondMain = `package main

import (
	"fmt"
	"net/http"

	_ "go.otherlode.dev/go/otherlode"
)

func main() {
	http.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {})
	fmt.Println("ready")
	select {}
}
`

func withSecondMain(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmd", "b", "main.go"), []byte(secondMain), 0o644); err != nil {
		t.Fatal(err)
	}
	writeProfile(t, filepath.Join(dir, "cmd", "b", "default.pgo"))
}

func endpointsPGO(t *testing.T, two bool) endpointApp {
	t.Helper()
	dir := fixture(t, "endpoints")
	writeProfile(t, filepath.Join(dir, "default.pgo"))
	args := []string{"-o", "app", "."}
	bin := filepath.Join(dir, "app")
	if two {
		withSecondMain(t, dir)
		args = []string{"-o", "bin/", ".", "./cmd/b"}
		bin = filepath.Join(dir, "bin", "endpoints")
	}
	out, err := runIn(dir, goEnv(endpointsRule), toolBin, append([]string{"build"}, args...)...)
	if err != nil {
		t.Fatalf("otherlode-go build %v: %v\n%s", args, err, out)
	}
	return endpointApp{dir, bin}
}

func TestEndpointsCountInAPGOBuild(t *testing.T) {
	for _, tc := range []struct {
		name string
		two  bool
	}{
		{"default profile", false},
		{"two mains", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := endpointsPGO(t, tc.two)
			got, _ := runEndpoints(t, app, "serve", countsDone(serveWant))
			checkServeCounts(t, got)
			checkNaming(t, got)
		})
	}
}

func TestEndpointsCountUnderAnExplicitProfile(t *testing.T) {
	dir := fixture(t, "endpoints")
	prof := filepath.Join(t.TempDir(), "profile.pgo")
	writeProfile(t, prof)
	out, err := runIn(dir, goEnv(endpointsRule), toolBin, "build", "-pgo="+prof, "-o", "app", ".")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got, _ := runEndpoints(t, endpointApp{dir, filepath.Join(dir, "app")}, "serve", countsDone(serveWant))
	checkServeCounts(t, got)
}

func TestBasicCountsAndFlushesOnExitInAPGOBuild(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		two  bool
	}{
		{"one main", []string{"build", "-o", "app", "."}, false},
		{"a main and a library", []string{"build", "-o", "bin/", "./..."}, false},
		{"two mains", []string{"build", "-o", "bin/", ".", "./cmd/b"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t, "basic")
			writeProfile(t, filepath.Join(dir, "default.pgo"))
			mainGo := filepath.Join(dir, "main.go")
			src, err := os.ReadFile(mainGo)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(mainGo, bytes.Replace(src, []byte("\tselect {}\n"), []byte("\tos.Exit(0)\n"), 1), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.two {
				withSecondMain(t, dir)
			}
			bin := filepath.Join(dir, "app")
			if tc.args[2] == "bin/" {
				bin = filepath.Join(dir, "bin", "basic")
			}
			buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, tc.args...)
			col, url := newCollector(t)
			startApp(t, bin, appEnv(url, "OTHERLODE_FLUSH_INTERVAL_SECONDS=300"))
			got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
			hits, _, _ := hitsAfterFirstComplete(got)
			want := map[probeKey]int64{
				{"example.com/basic/main.go", "main"}:             1,
				{"example.com/basic/shop.Service", "Place"}:       1,
				{"example.com/basic/shop.Service", "Place.func1"}: 1,
				{"example.com/basic/shop/total.go", "Total"}:      1,
			}
			if !mapsEqual(hits, want) {
				t.Errorf("hits %v, want %v", hits, want)
			}
		})
	}
}

func TestGoTestWeavesAModuleWithAProfile(t *testing.T) {
	dir := fixture(t, "basic")
	writeProfile(t, filepath.Join(dir, "default.pgo"))
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	col, url := newCollector(t)
	out := buildWith(t, dir, append(rules, appEnv(url, "BASIC_WAIT=1")...), "test", "-count=1", "-run", "TestWaitForFlush", "./...")
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, _, _ := hitsAfterFirstComplete(got)
	if hits[probeKey{"example.com/basic/shop/total.go", "Total"}] != 1 || len(skippedClasses(got)) != 0 {
		t.Fatalf("hits %v skipped %v\n%s", hits, skippedClasses(got), out)
	}
}

func TestStackTracesKeepLinesInAPGOBuild(t *testing.T) {
	dir := fixture(t, "basic")
	writeProfile(t, filepath.Join(dir, "default.pgo"))
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, "build", "-o", "woven", ".")
	if out, err := runIn(dir, goEnv(), "go", "build", "-o", "plain", "."); err != nil {
		t.Fatalf("plain build: %v\n%s", err, out)
	}
	woven, plain := panicTrace(t, dir, "./woven"), panicTrace(t, dir, "./plain")
	if woven != plain {
		t.Fatalf("woven trace:\n%s\nplain trace:\n%s", woven, plain)
	}
}

func TestGinCountsInATwoMainPGOBuild(t *testing.T) {
	dir := ginDir(t, "v1.12.0")
	writeProfile(t, filepath.Join(dir, "default.pgo"))
	other := filepath.Join(dir, "cmd", "b")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "main.go"), []byte(secondMain), 0o644); err != nil {
		t.Fatal(err)
	}
	writeProfile(t, filepath.Join(other, "default.pgo"))
	if out, err := runIn(dir, goEnv(ginRule), toolBin, "build", "-o", "bin/", ".", "./cmd/b"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got, out := runGinApp(t, filepath.Join(dir, "bin", "ginapp"), ginCounted)
	checkGinCounts(t, got, out)
	checkGinNaming(t, got)
}

func TestImportPathCallsOnlyATestVariantAVariant(t *testing.T) {
	for _, tc := range []struct {
		full, path string
		variant    bool
	}{
		{"net/http", "net/http", false},
		{"net/http [example.com/app/cmd/a]", "net/http", false},
		{"example.com/p [example.com/p.test]", "example.com/p", true},
		{"example.com/p_test [example.com/p.test]", "example.com/p_test", true},
		{"example.com/p [example.com/q.test]", "example.com/p", false},
		{"net/http [example.com/app/cmd/b.test]", "net/http", false},
		{"example.com/b.test [example.com/b.test.test]", "example.com/b.test", true},
	} {
		t.Setenv("TOOLEXEC_IMPORTPATH", tc.full)
		if path, variant := importPath(); path != tc.path || variant != tc.variant {
			t.Errorf("importPath(%q) = %q, %v", tc.full, path, variant)
		}
	}
}
