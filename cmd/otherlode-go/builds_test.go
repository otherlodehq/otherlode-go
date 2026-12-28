package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func skippedClasses(got []payload) map[string]string {
	out := map[string]string{}
	for _, p := range got {
		if p.path == "/v1/otherlode/manifest" {
			for _, s := range p.msg.Msgs(4) {
				out[s.Str(1)] = s.Str(2)
			}
		}
	}
	return out
}

func TestLinkCheckCatchesTagsTheListingMissed(t *testing.T) {
	dir := fixture(t, "tagged")
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/tagged")
	out, err := runIn(dir, env, "go", "build", "-toolexec="+toolBin, "-tags", "extra", "-o", "app", ".")
	if err == nil || !strings.Contains(out, "example.com/tagged/extra") || !strings.Contains(out, "otherlode-go build") {
		t.Fatalf("err %v\n%s", err, out)
	}
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/tagged"}, "build", "-tags", "extra", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, _, _ := hitsAfterFirstComplete(got)
	if hits[probeKey{"example.com/tagged/extra/extra.go", "Hello"}] != 1 {
		t.Fatalf("hits %v", hits)
	}
}

func TestRaceBuildCountsAndKeepsTheAppsRaces(t *testing.T) {
	dir := fixture(t, "racy")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/racy"}, "build", "-race", "-o", "app", ".")
	col, url := newCollector(t)
	out := startApp(t, filepath.Join(dir, "app"), appEnv(url))
	col.waitFor(t, func(p []payload) bool {
		hits, _, ok := hitsAfterFirstComplete(p)
		return ok && hits[probeKey{"example.com/racy/main.go", "quick"}] > 10
	})
	time.Sleep(1500 * time.Millisecond)
	if n := strings.Count(out.String(), "WARNING: DATA RACE"); n != 1 {
		t.Fatalf("%d race reports, want 1 (the app's own):\n%s", n, out)
	}
	if strings.Contains(out.String(), "otherlode") && strings.Contains(out.String(), "DATA RACE\nRead at") && strings.Contains(out.String(), "go.otherlode.dev") {
		t.Fatalf("a race report names the runtime:\n%s", out)
	}
}

func TestCgoPackageIsReportedSkipped(t *testing.T) {
	dir := fixture(t, "cgoapp")
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/cgoapp", "CGO_ENABLED=1"}, "build", "-o", "app", ".")
	col, url := newCollector(t)
	startApp(t, filepath.Join(dir, "app"), appEnv(url))
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	if r := skippedClasses(got)["example.com/cgoapp/native"]; r != "cgo package, not woven" {
		t.Fatalf("skipped %v", skippedClasses(got))
	}
	if hits, _, _ := hitsAfterFirstComplete(got); hits[probeKey{"example.com/cgoapp/main.go", "main"}] != 1 {
		t.Fatalf("hits %v", hits)
	}
}

func TestGoTestBuildsWeave(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	out := buildWith(t, dir, rules, "test", "./...")
	if !strings.Contains(out, "ok  \texample.com/basic/shop") {
		t.Fatalf("test output:\n%s", out)
	}
	col, url := newCollector(t)
	out = buildWith(t, dir, append(rules, appEnv(url, "BASIC_WAIT=1")...), "test", "-count=1", "-run", "TestWaitForFlush", ".")
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, _, _ := hitsAfterFirstComplete(got)
	if hits[probeKey{"example.com/basic/shop/total.go", "Total"}] != 1 || len(skippedClasses(got)) != 0 {
		t.Fatalf("hits %v skipped %v\n%s", hits, skippedClasses(got), out)
	}
}

func TestGoTestCoverWeavesTheCoverOutput(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	if out := buildWith(t, dir, rules, "test", "-cover", "./..."); !strings.Contains(out, "coverage:") {
		t.Fatalf("test output:\n%s", out)
	}
	col, url := newCollector(t)
	out := buildWith(t, dir, append(rules, appEnv(url, "BASIC_WAIT=1")...), "test", "-count=1", "-coverpkg=./...", "-run", "TestWaitForFlush", ".")
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, locs, _ := hitsAfterFirstComplete(got)
	if hits[probeKey{"example.com/basic/shop/total.go", "Total"}] != 1 {
		t.Fatalf("hits %v\n%s", hits, out)
	}
	for k := range locs {
		if strings.Contains(k.class, "cover") {
			t.Errorf("class %v", k)
		}
	}
	if l := locs[probeKey{"example.com/basic/shop.Service", "Place"}]; l.Int(7) != 7 {
		t.Fatalf("Place at line %d", l.Int(7))
	}
}

func TestGoTestCoverWithTrimpathWeavesTheCoverOutput(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	if out := buildWith(t, dir, rules, "test", "-cover", "-trimpath", "./..."); !strings.Contains(out, "coverage:") {
		t.Fatalf("test output:\n%s", out)
	}
}

func TestGoTestCoverpkgWithAPackageWithoutTestFilesWeaves(t *testing.T) {
	dir := fixture(t, "untested")
	col, url := newCollector(t)
	env := append([]string{"OTHERLODE_INCLUDE_PACKAGES=example.com/untested"}, appEnv(url, "BASIC_WAIT=1")...)
	out := buildWith(t, dir, env, "test", "-count=1", "-coverpkg=./...", "-coverprofile="+filepath.Join(t.TempDir(), "c.out"), "./...")
	if !regexp.MustCompile(`example.com/untested/extra\s+coverage: `).MatchString(out) {
		t.Fatalf("test output:\n%s", out)
	}
	got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
	hits, _, _ := hitsAfterFirstComplete(got)
	if hits[probeKey{"example.com/untested/shop/total.go", "Total"}] != 1 {
		t.Fatalf("hits %v\n%s", hits, out)
	}
}

func TestRefusesAnotherToolexec(t *testing.T) {
	dir := fixture(t, "basic")
	rules := "OTHERLODE_INCLUDE_PACKAGES=example.com/basic"
	envFile := func(line string) string {
		p := filepath.Join(t.TempDir(), "env")
		if err := os.WriteFile(p, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	refused := func(name, wantTail string, env []string, args ...string) {
		t.Helper()
		out, err := runIn(dir, goEnv(env...), toolBin, args...)
		if err == nil || !strings.Contains(out, "Orchestrion") || !strings.Contains(out, wantTail) {
			t.Fatalf("%s: err %v, want %q\n%s", name, err, wantTail, out)
		}
	}
	refused("GOFLAGS", "remove -toolexec=/usr/bin/env from GOFLAGS", []string{rules, "GOFLAGS=-mod=mod -toolexec=/usr/bin/env"}, "build", "-o", "app", ".")
	refused("GOFLAGS quoted", "remove -toolexec=otelc toolexec from GOFLAGS", []string{rules, "GOFLAGS='-toolexec=otelc toolexec'"}, "build", "-o", "app", ".")
	refused("GOFLAGS double quoted", "remove --toolexec=a b from GOFLAGS", []string{rules, `GOFLAGS="--toolexec=a b" -mod=mod`}, "build", "-o", "app", ".")
	refused("GOFLAGS with -changed", "remove -toolexec=/usr/bin/env from GOFLAGS", []string{rules, "GOFLAGS=-toolexec=/usr/bin/env -mod=mod -changed"}, "build", "-o", "app", ".")
	refused("GOFLAGS with -json", "remove -toolexec=/usr/bin/env from GOFLAGS", []string{rules, "GOFLAGS=-mod=mod -json -toolexec=/usr/bin/env"}, "build", "-o", "app", ".")
	refused("GOFLAGS empty value", "remove -toolexec= from GOFLAGS", []string{rules, "GOFLAGS=-toolexec="}, "build", "-o", "app", ".")
	refused("build argument", "remove -toolexec=/x y from the build flags", []string{rules}, "build", "-toolexec=/x y", "-o", "app", ".")
	refused("build argument split", "remove -toolexec from the build flags", []string{rules}, "build", "-toolexec", "/x", "-o", "app", ".")
	refused("go env file", "remove -toolexec=otelc toolexec from the GOFLAGS that go env -w set", []string{rules, "GOFLAGS=", "GOENV=" + envFile("GOFLAGS='-toolexec=otelc toolexec'")}, "build", "-o", "app", ".")
	if out, err := runIn(dir, goEnv(rules, "GOFLAGS=-mod=mod", "GOENV="+envFile("GOFLAGS='-toolexec=otelc toolexec'")), toolBin, "build", "-o", "app", "."); err != nil {
		t.Fatalf("GOFLAGS over a go env file: %v\n%s", err, out)
	}
	out, err := runIn(dir, goEnv(rules, "GOFLAGS='-mod=mod"), toolBin, "build", "-o", "app", ".")
	if err == nil || !strings.Contains(out, "otherlode-go: GOFLAGS cannot be read: unterminated ' string") {
		t.Fatalf("unterminated quote: err %v\n%s", err, out)
	}
	for _, chain := range []string{toolBin + " /usr/bin/env", toolBin + " otelc", toolBin + " go", toolBin + " go tool", toolBin + " /x/go tool covdata", toolBin + " /x/go tool covdata percent -i", toolBin + " /x/go tool covdata textfmt -i"} {
		out, err := runIn(dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), "go", "build", "-toolexec="+chain, "-o", "app", ".")
		if err == nil || !strings.Contains(out, "only -toolexec tool") {
			t.Fatalf("%s: err %v\n%s", chain, err, out)
		}
	}
}

func TestRefusesSourceAnotherToolRewrote(t *testing.T) {
	dir := fixture(t, "basic")
	p := filepath.Join(dir, "shop", "total.go")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, append([]byte("//line /orig/total.go:1\n"), src...), 0o644)
	out, err := runIn(dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), toolBin, "build", "-o", "app", ".")
	if err == nil || !strings.Contains(out, "//line directive") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestRefusesSourceAnotherToolRewroteUnderCover(t *testing.T) {
	dir := fixture(t, "basic")
	p := filepath.Join(dir, "shop", "total.go")
	src, _ := os.ReadFile(p)
	os.WriteFile(p, append([]byte("//line /orig/total.go:1\n"), src...), 0o644)
	out, err := runIn(dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), toolBin, "build", "-cover", "-o", "app", ".")
	if err == nil || !strings.Contains(out, "//line directive") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestRefusesFirstLineNamingGoFile(t *testing.T) {
	for _, first := range []string{
		"//line /orig/total.go:1:1\n",
		"//line /home/dev/app/shop/total.go:12:3\n",
		"//line total.go:1\n",
	} {
		for _, mode := range [][]string{{"build", "-o", "app", "."}, {"build", "-cover", "-o", "app", "."}} {
			dir := fixture(t, "basic")
			prependLine(t, filepath.Join(dir, "shop", "total.go"), first)
			out, err := runIn(dir, goEnv("OTHERLODE_INCLUDE_PACKAGES=example.com/basic"), toolBin, mode...)
			if err == nil || !strings.Contains(out, "//line directive") {
				t.Fatalf("%q %v: err %v\n%s", first, mode, err, out)
			}
		}
	}
}

func prependLine(t *testing.T, path, line string) {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte(line), src...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWeavesFirstLineNamingAnotherFile(t *testing.T) {
	for _, first := range []string{"//line scan.rl:1\n", "//line scan.rl:1:1\n"} {
		for _, mode := range [][]string{{"build", "-o", "app", "."}, {"build", "-cover", "-o", "app", "."}} {
			dir := fixture(t, "basic")
			prependLine(t, filepath.Join(dir, "shop", "service.go"), first)
			buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, mode...)
			col, url := newCollector(t)
			startApp(t, filepath.Join(dir, "app"), appEnv(url))
			got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
			hits, locs, _ := hitsAfterFirstComplete(got)
			k := probeKey{"example.com/basic/shop.Service", "Place"}
			if hits[k] != 1 || locs[k].Int(7) != 8 || len(skippedClasses(got)) != 0 {
				t.Fatalf("%q %v: hits %v place at line %d skipped %v", first, mode, hits, locs[k].Int(7), skippedClasses(got))
			}
		}
	}
}

func waitOutput(t *testing.T, bin string, env []string, want string) string {
	t.Helper()
	out := startApp(t, bin, env)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !strings.Contains(out.String(), want) {
		time.Sleep(50 * time.Millisecond)
	}
	return out.String()
}

func TestRuntimeTurnsOff(t *testing.T) {
	dir := fixture(t, "basic")
	if out, err := runIn(dir, goEnv(), "go", "build", "-o", "plain", "."); err != nil {
		t.Fatal(err, out)
	}
	buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, "build", "-o", "woven", ".")
	col, url := newCollector(t)

	out := waitOutput(t, filepath.Join(dir, "plain"), appEnv(url), "otherlode: error:")
	if strings.Count(out, "otherlode: error: this binary was not built with otherlode-go") != 1 {
		t.Fatalf("plain build output:\n%s", out)
	}
	out = waitOutput(t, filepath.Join(dir, "woven"), appEnv("ftp://collector"), "otherlode: error:")
	if strings.Count(out, "otherlode: error: OTHERLODE_EXPORT_URL must be an absolute http or https URL, so the agent is off") != 1 {
		t.Fatalf("bad URL output:\n%s", out)
	}
	out = waitOutput(t, filepath.Join(dir, "woven"), appEnv(url, "OTHERLODE_INCLUDE_PACKAGES=example.com/other"), "otherlode: warning:")
	if !strings.Contains(out, "otherlode: warning: OTHERLODE_INCLUDE_PACKAGES is 'example.com/other' here but 'example.com/basic' when this binary was built") {
		t.Fatalf("rules warning output:\n%s", out)
	}
	col.waitFor(t, func(p []payload) bool { return len(p) > 0 })
	time.Sleep(500 * time.Millisecond)
	col.mu.Lock()
	defer col.mu.Unlock()
	for _, p := range col.got {
		if p.msg.Msg(1).Str(3) == "" && p.msg.Msg(14).Str(3) == "" {
			t.Fatalf("payload without an instance %v", p)
		}
	}
}

const noRuntimeWarning = "go.otherlode.dev/go/otherlode, so it reports nothing"

func TestTestBinaryWithoutRuntimeWarns(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	out := buildWith(t, dir, rules, "test", "-count=1", "./shop")
	want := "otherlode-go: warning: example.com/basic/shop.test links packages inside the include rules but does not import " + noRuntimeWarning
	if !strings.Contains(out, "ok  \texample.com/basic/shop") || strings.Count(out, want) != 1 {
		t.Fatalf("test output:\n%s", out)
	}
}

func TestTestBinaryWithRuntimeDoesNotWarn(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}
	out := buildWith(t, dir, rules, "test", "-count=1", ".")
	if !strings.Contains(out, "ok  \texample.com/basic") || strings.Contains(out, noRuntimeWarning) {
		t.Fatalf("test output:\n%s", out)
	}
}

func TestTestBinaryLinkingNoWovenPackageDoesNotWarn(t *testing.T) {
	dir := fixture(t, "basic")
	rules := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/other"}
	out := buildWith(t, dir, rules, "test", "-count=1", "./shop")
	if !strings.Contains(out, "ok  \texample.com/basic/shop") || strings.Contains(out, noRuntimeWarning) {
		t.Fatalf("test output:\n%s", out)
	}
}

func TestBuildWithJSONInGOFLAGS(t *testing.T) {
	goenv := func(line string) string {
		p := filepath.Join(t.TempDir(), "env")
		if err := os.WriteFile(p, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		name  string
		plain bool
		env   []string
	}{
		{"GOFLAGS", false, []string{"GOFLAGS=-mod=mod -json", "GOENV=" + goenv("GOPROXY=off")}},
		{"GOFLAGS only json", false, []string{"GOFLAGS=-json", "GOENV=" + goenv("GOPROXY=off")}},
		{"go env file", false, []string{"GOFLAGS=", "GOENV=" + goenv("GOFLAGS=-mod=mod -json")}},
		{"go env file only json", false, []string{"GOFLAGS=", "GOENV=" + goenv("GOFLAGS=-json")}},
		{"go env file double dash", false, []string{"GOFLAGS=", "GOENV=" + goenv("GOFLAGS=-mod=mod --json=true")}},
		{"plain go build, go env file", true, []string{"GOFLAGS=", "GOENV=" + goenv("GOFLAGS='-ldflags=-s -w' -json")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := fixture(t, "basic")
			env := append([]string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic"}, c.env...)
			name, args := toolBin, []string{"build", "-o", "app", "."}
			if c.plain {
				name, args = "go", []string{"build", "-toolexec=" + toolBin, "-o", "app", "."}
			}
			out, err := runIn(dir, goEnv(env...), name, args...)
			if err != nil {
				t.Fatalf("build: %v\n%s", err, out)
			}
			col, url := newCollector(t)
			startApp(t, filepath.Join(dir, "app"), appEnv(url))
			got := col.waitFor(t, func(p []payload) bool { _, _, ok := hitsAfterFirstComplete(p); return ok })
			hits, _, _ := hitsAfterFirstComplete(got)
			if hits[probeKey{"example.com/basic/shop.Service", "Place"}] != 1 {
				t.Fatalf("hits %v", hits)
			}
		})
	}
}

func TestBuildKeepsAQuotedGOFLAGSFieldWhole(t *testing.T) {
	dir := fixture(t, "basic")
	spaced := filepath.Join(t.TempDir(), "my  mods")
	if err := os.MkdirAll(spaced, 0o755); err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spaced, "go.mod"), mod, 0o644); err != nil {
		t.Fatal(err)
	}
	goenv := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(goenv, []byte("GOPROXY=off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := []string{"OTHERLODE_INCLUDE_PACKAGES=example.com/basic", "GOENV=" + goenv, "GOFLAGS=-mod=mod '-modfile=" + filepath.Join(spaced, "go.mod") + "'"}
	if out, err := runIn(dir, goEnv(env...), toolBin, "build", "-o", "app", "."); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
}

func addReindex(t *testing.T, dir string) {
	t.Helper()
	cmd := filepath.Join(dir, "cmd", "reindex")
	if err := os.MkdirAll(cmd, 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package main\n\nimport \"example.com/basic/shop\"\n\nvar _ = shop.Total\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(cmd, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestASecondMainWithoutTheRuntime(t *testing.T) {
	const rule = "OTHERLODE_INCLUDE_PACKAGES=example.com/basic"
	dir := fixture(t, "basic")
	addReindex(t, dir)
	if out := buildWith(t, dir, []string{rule}, "test", "-count=1", "./..."); !strings.Contains(out, "ok  \texample.com/basic/shop") {
		t.Fatalf("test output:\n%s", out)
	}
	bins := filepath.Join(dir, "bins") + string(filepath.Separator)
	out, err := runIn(dir, goEnv(rule), toolBin, "build", "-o", bins, "./...")
	if want := "main package example.com/basic/cmd/reindex must import the runtime"; err == nil || !strings.Contains(out, want) {
		t.Fatalf("err %v, want %q\n%s", err, want, out)
	}
	out = buildWith(t, dir, []string{rule, "OTHERLODE_EXCLUDE_PACKAGES=example.com/basic/cmd"}, "build", "-o", bins, "./...")
	if want := "otherlode-go: warning: example.com/basic/cmd/reindex is excluded and does not import " + noRuntimeWarning; strings.Count(out, want) != 1 {
		t.Fatalf("want %q\n%s", want, out)
	}
}

func TestAnIncludeRuleThatMatchesNoPackageWarns(t *testing.T) {
	dir := fixture(t, "basic")
	const start = "otherlode-go: warning: OTHERLODE_INCLUDE_PACKAGES names '"
	for rules, want := range map[string]string{
		"example.com/basic,example.com/biling":    "example.com/biling', which matches no package in this build, so it counts nothing\n",
		"example.com/basic/...":                   "example.com/basic/...', which matches no package in this build, so it counts nothing; leave out the dots, since a path covers every package below it\n",
		"example.com/basic;example.com/other":     "example.com/basic;example.com/other', which matches no package in this build, so it counts nothing; separate the paths with commas\n",
		"example.com/basic\nexample.com/other":    "example.com/basic example.com/other', which matches no package in this build, so it counts nothing; separate the paths with commas\n",
		"example.com/basic,./shop":                "./shop', which matches no package in this build, so it counts nothing; use the import path in place of a directory\n",
		"example.com/basic":                       "",
		"example.com/basic,example.com/basic/lib": "",
	} {
		t.Run(rules, func(t *testing.T) {
			if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "lib", "lib.go"), []byte("package lib\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			out := buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + rules}, "build", "-o", "app", ".")
			if want == "" && strings.Contains(out, start) || want != "" && strings.Count(out, start+want) != 1 {
				t.Fatalf("want %q\n%s", want, out)
			}
		})
	}
}
