package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gateMod = "example.com/gate"

func runGate(t *testing.T, dir string) string {
	t.Helper()
	out, err := runIn(dir, appEnv("http://127.0.0.1:1"), filepath.Join(dir, "app"))
	if err != nil {
		t.Fatalf("running the app: %v\n%s", err, out)
	}
	return gateLine(t, out)
}

func gateLine(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "gate: "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatalf("no gate line in:\n%s", out)
	return ""
}

func buildGate(t *testing.T, dir string, rules string, exclude string, args ...string) {
	t.Helper()
	env := []string{"OTHERLODE_INCLUDE_PACKAGES=" + rules, "OTHERLODE_EXCLUDE_PACKAGES=" + exclude}
	buildWith(t, dir, env, append(append([]string{"build"}, args...), "-o", "app", "./cmd/app")...)
}

func TestTheGatePassesWhenEveryPackageIsInsideTheRules(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod, "")
	if got := runGate(t, dir); got != "pass" {
		t.Fatalf("gate %q", got)
	}
}

func TestTheGateFailsAndNamesMainWhenTheRulesLeaveMainOut(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, strings.Join([]string{gateMod + "/s", gateMod + "/r", gateMod + "/q", gateMod + "/x"}, ","), "")
	want := "fail: a package outside the include rules imports one inside them: " + gateMod + "/cmd/app"
	if got := runGate(t, dir); got != want {
		t.Fatalf("gate %q, want %q", got, want)
	}
}

func TestTheGateFailsAndNamesAnOutOfScopePackageThatImportsAnInScopeOne(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod+"/cmd/app,"+gateMod+"/x", "", "-tags", "link")
	want := "fail: a package outside the include rules imports one inside them: " + gateMod + "/q"
	if got := runGate(t, dir); got != want {
		t.Fatalf("gate %q, want %q", got, want)
	}
}

func TestTheGateSeesAnImportInAFileOnlyARaceBuildCompiles(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod+"/cmd/app,"+gateMod+"/x", "", "-race")
	want := "fail: a package outside the include rules imports one inside them: " + gateMod + "/q"
	if got := runGate(t, dir); got != want {
		t.Fatalf("gate %q, want %q", got, want)
	}
}

func TestTheGateFailsForABuildThatRunsToolexecWithoutTheWrapper(t *testing.T) {
	dir := fixture(t, "gate")
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES="+gateMod, "OTHERLODE_EXCLUDE_PACKAGES=", "OTHERLODE_GO_LIST_FLAGS=", "OTHERLODE_GO_OVERLAY=")
	if out, err := runIn(dir, env, "go", "build", "-toolexec="+toolBin, "-o", "app", "./cmd/app"); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	if got := runGate(t, dir); got != "fail: the build did not run through the otherlode-go command" {
		t.Fatalf("gate %q", got)
	}
	buildGate(t, dir, gateMod, "")
	if got := runGate(t, dir); got != "pass" {
		t.Fatalf("gate %q after a build through the wrapper", got)
	}
}

func TestTheGateFailsForATestBinary(t *testing.T) {
	dir := fixture(t, "gate")
	out := buildWith(t, dir, []string{"OTHERLODE_INCLUDE_PACKAGES=" + gateMod + "/x"}, "test", "-count=1", "-v", "./x")
	got := gateLine(t, out)
	if !strings.HasPrefix(got, "fail: ") || !strings.Contains(got, "this is a test binary") {
		t.Fatalf("gate %q\n%s", got, out)
	}
}

func TestTheGateFailsForABuildWithAnOverlay(t *testing.T) {
	dir := fixture(t, "gate")
	cfg := filepath.Join(t.TempDir(), "overlay.json")
	body := fmt.Sprintf(`{"Replace":{%q:%q}}`, filepath.Join(dir, "q", "q.go"), filepath.Join(dir, "q", "q.go"))
	if err := os.WriteFile(cfg, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	buildGate(t, dir, gateMod, "", "-overlay", cfg)
	if got := runGate(t, dir); got != "fail: the build used -overlay" {
		t.Fatalf("gate %q", got)
	}
	buildGate(t, dir, gateMod, "")
	if got := runGate(t, dir); got != "pass" {
		t.Fatalf("gate %q after a build without it", got)
	}
}

func overlayOfQ(t *testing.T, dir string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "overlay.json")
	q := filepath.Join(dir, "q", "q.go")
	if err := os.WriteFile(cfg, []byte(fmt.Sprintf(`{"Replace":{%q:%q}}`, q, q)), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newerGoModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/newer\n\ngo 1.99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTheGateFailsForAnOverlayAfterAFlagValueThatReadsAsArgs(t *testing.T) {
	dir := fixture(t, "gate")
	buildGate(t, dir, gateMod, "", "-asmflags", "-args", "-overlay="+overlayOfQ(t, dir))
	if got := runGate(t, dir); got != "fail: the build used -overlay" {
		t.Fatalf("gate %q", got)
	}
}

func TestTheGateFailsForAGoEnvFileOverlayWhenCNamesTheModule(t *testing.T) {
	dir := fixture(t, "gate")
	envFile := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(envFile, []byte("GOFLAGS=-mod=mod -overlay="+overlayOfQ(t, dir)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES="+gateMod, "GOFLAGS=", "GOENV="+envFile, "GOTOOLCHAIN=auto")
	if out, err := runIn(newerGoModule(t), env, toolBin, "build", "-C", dir, "-o", "app", "./cmd/app"); err != nil {
		t.Fatalf("otherlode-go build: %v\n%s", err, out)
	}
	if got := runGate(t, dir); got != "fail: the build used -overlay" {
		t.Fatalf("gate %q", got)
	}
}

func TestAToolexecInTheGoEnvFileIsRefusedWhenCNamesTheModule(t *testing.T) {
	dir := fixture(t, "gate")
	envFile := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(envFile, []byte("GOFLAGS=-toolexec=/usr/bin/env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES="+gateMod, "GOFLAGS=", "GOENV="+envFile, "GOTOOLCHAIN=auto")
	for _, chdir := range [][]string{{"-C", dir}, {"-C=" + dir}, {"--C=" + dir}} {
		out, err := runIn(newerGoModule(t), env, toolBin, append(append([]string{"build"}, chdir...), "-o", "app", "./cmd/app")...)
		if err == nil || !strings.Contains(out, "remove -toolexec=/usr/bin/env") {
			t.Errorf("%q: err %v\n%s", chdir, err, out)
		}
	}
}

func TestTheBuildFailsWhenGoEnvFails(t *testing.T) {
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES="+gateMod, "GOTOOLCHAIN=auto")
	out, err := runIn(newerGoModule(t), env, toolBin, "build", "./...")
	if err == nil || !strings.Contains(out, "otherlode-go: go env failed, so GOFLAGS cannot be read: ") || !strings.Contains(out, "go1.99") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestBuildsWithCAndArgsWork(t *testing.T) {
	dir := fixture(t, "gate")
	env := goEnv("OTHERLODE_INCLUDE_PACKAGES=" + gateMod)
	for _, args := range [][]string{
		{"build", "-C", dir, "-o", "app", "./cmd/app"},
		{"build", "-C=" + dir, "-o", "app", "./cmd/app"},
		{"test", "-C", dir, "-count=1", "./x", "-args", "-test.v"},
	} {
		if out, err := runIn(t.TempDir(), env, toolBin, args...); err != nil {
			t.Errorf("%q: %v\n%s", args, err, out)
		}
	}
}

func TestTheGateFollowsAnImportAddedThreeHopsFromMainWithAWarmCache(t *testing.T) {
	dir := fixture(t, "gate")
	rules := gateMod + "/cmd/app," + gateMod + "/x"
	check := func(step, want string) {
		t.Helper()
		buildGate(t, dir, rules, "")
		if got := runGate(t, dir); got != want {
			t.Fatalf("%s: gate %q, want %q", step, got, want)
		}
	}
	check("first build", "pass")
	check("cached rebuild", "pass")
	q := filepath.Join(dir, "q", "q.go")
	src, err := os.ReadFile(q)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(q, []byte(strings.Replace(string(src), "41", "42", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	check("body-only change", "pass")
	extra := filepath.Join(dir, "q", "extra.go")
	if err := os.WriteFile(extra, []byte("package q\n\nimport \""+gateMod+"/x\"\n\n//go:noinline\nfunc extra() int { return x.H() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("import added", "fail: a package outside the include rules imports one inside them: "+gateMod+"/q")
	if err := os.Remove(extra); err != nil {
		t.Fatal(err)
	}
	check("import removed", "pass")
}
