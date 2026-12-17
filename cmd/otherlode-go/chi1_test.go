package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const chi1Rule = "OTHERLODE_INCLUDE_PACKAGES=example.com/chiapp"

var chi1Releases = []string{"v1.5.2", "v1.5.5"}

var chi1RaceReleases = []string{"v1.5.5"}

var chi1Unmatched = map[string]string{
	"v1.5.1":              "the body of Mux.ServeHTTP in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5",
	"v4.1.2+incompatible": "the body of type Context in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5",
}

func chi1Source(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), []byte(strings.ReplaceAll(string(b), "github.com/go-chi/chi/v5", "github.com/go-chi/chi")), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func chi1Copy(t *testing.T, dst, src, to, extra string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "chi1", src))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, to), append(b, extra...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func chi1Dir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "chiapp")
	chi1Source(t, "testdata/chi5/routes", filepath.Join(dst, "routes"))
	chi1Source(t, "testdata/chi5/main.go", filepath.Join(dst, "main.go"))
	chi1Copy(t, dst, version+"/go.mod", "go.mod", "\nreplace go.otherlode.dev/go => "+repoRoot+"\n")
	chi1Copy(t, dst, version+"/go.sum", "go.sum", "")
	return dst
}

func chi1PlainDir(t *testing.T, version string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "chiapp")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	chi1Copy(t, dst, "plain/main.go", "main.go", "")
	chi1Copy(t, dst, version+"/go.mod", "go.mod", "\nreplace go.otherlode.dev/go => "+repoRoot+"\n")
	chi1Copy(t, dst, version+"/go.sum", "go.sum", "")
	return dst
}

func chi1Endpoints(got []payload) map[string]*endpoint { return chiEndpoints(got, "chi-1") }

func checkChi1Counts(t *testing.T, got []payload, out string) {
	t.Helper()
	checkChiCounts(t, got, out, "chi-1", 49152)
}

func checkChi1Naming(t *testing.T, got []payload) {
	t.Helper()
	checkChiNaming(t, got, "chi-1", "github.com/go-chi/chi")
}

func TestChi1RoutesAreDeclaredAndCounted(t *testing.T) {
	for _, v := range chi1Releases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, chi1Dir(t, v), chi1Rule)
			got, out := runGinApp(t, app, chiCounted(chi5Want(), "chi-1"))
			checkChi1Counts(t, got, out)
			checkChi1Naming(t, got)
		})
	}
}

func TestChi1RoutesAreCountedUnderRace(t *testing.T) {
	for _, v := range chi1RaceReleases {
		t.Run(v, func(t *testing.T) {
			app := buildEchoRule(t, toolBin, chi1Dir(t, v), chi1Rule, "-race")
			got, out := runGinApp(t, app, chiCounted(chi5Want(), "chi-1"))
			if strings.Contains(out, "DATA RACE") {
				t.Fatalf("race report:\n%s", out)
			}
			checkChi1Counts(t, got, out)
			checkChi1Naming(t, got)
		})
	}
}

func TestChi1ReleasesTheWeaveDoesNotReadStayUnwovenAndLink(t *testing.T) {
	for v, reason := range chi1Unmatched {
		t.Run(v, func(t *testing.T) {
			got, out := runGinApp(t, buildEchoRule(t, toolBin, chi1PlainDir(t, v), chi1Rule), ginDisabled)
			checkChiOff(t, got, out, "chi-1", reason)
			if !strings.Contains(out, "served 200") {
				t.Errorf("the app did not serve:\n%s", out)
			}
		})
	}
}

func chi1ModuleCache(t *testing.T, version string) string {
	t.Helper()
	out, err := runIn(".", goEnv(), "go", "env", "GOMODCACHE")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "go-chi", "chi@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("chi %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/go-chi/chi@%s", version, version)
	}
	return dir
}

func TestChi1WithAChangedBodyStaysUnwovenAndLinks(t *testing.T) {
	dir := chi1Dir(t, "v1.5.5")
	copyWritable(t, chi1ModuleCache(t, "v1.5.5"), filepath.Join(dir, "chi"))
	p := filepath.Join(dir, "chi", "tree.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "rctx.routeParams.Keys = append(rctx.routeParams.Keys, h.paramKeys...)\n\t\t\t\t\treturn xn", "rctx.routeParams.Keys = append(rctx.routeParams.Keys, h.paramKeys[:]...)\n\t\t\t\t\treturn xn", 1)
	if edited == string(b) {
		t.Fatal("the edit did not apply")
	}
	if err := os.WriteFile(p, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	gomod, _ := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append(gomod, []byte("\nreplace github.com/go-chi/chi => ./chi\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	got, out := runGinApp(t, buildEchoRule(t, toolBin, dir, chi1Rule), ginDisabled)
	checkChiOff(t, got, out, "chi-1", "node.findRoute")
}

func TestChi1InACoverBuildStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi1Dir(t, "v1.5.5"), chi1Rule, "-cover", "-coverpkg=all")
	got, out := runGinApp(t, app, ginDisabled)
	checkChiOff(t, got, out, "chi-1", "cover build")
}

func TestChi1InsideTheIncludeRulesStaysUnwovenAndLinks(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi1Dir(t, "v1.5.5"), chi1Rule+",github.com/go-chi/chi")
	got, out := runGinApp(t, app, ginDisabled)
	checkChiOff(t, got, out, "chi-1", "inside the include rules")
}

func chi1BothDir(t *testing.T, fixture string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "chiapp")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	chi1Copy(t, dst, fixture+"/main.go", "main.go", "")
	chi1Copy(t, dst, fixture+"/go.mod", "go.mod", "\nreplace go.otherlode.dev/go => "+repoRoot+"\n")
	chi1Copy(t, dst, fixture+"/go.sum", "go.sum", "")
	return dst
}

func checkChi5BothCounts(t *testing.T, got []payload) {
	t.Helper()
	current := chi5Endpoints(got)
	if len(current) != 2 {
		t.Fatalf("chi-5 routes %v", current)
	}
	for k, w := range map[string]int64{"GET /n/{id}": 5, "GET /n/never": 0} {
		if e := current[k]; e == nil || e.hits != w || e.loc.Int(1) < 32768+2 || e.loc.Int(1) >= 32768+8192 {
			t.Errorf("chi-5 endpoint %q is %v, want %d hits in its own ids", k, e, w)
		}
	}
}

func TestAnUnreadOldChiLinkedWithChiV5LeavesChi5Counting(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi1BothDir(t, "both-v4"), chi1Rule)
	done := func(got []payload) bool {
		n := chi5Endpoints(got)["GET /n/{id}"]
		return len(disabledIn(got)) > 0 && n != nil && n.hits == 5
	}
	got, out := runGinApp(t, app, done)
	checkChiOff(t, got, out, "chi-1", chi1Unmatched["v4.1.2+incompatible"])
	if d := disabledIn(got); len(d) != 1 {
		t.Errorf("disabled %v, want chi-1 alone", d)
	}
	checkChi5BothCounts(t, got)
	if m := regexp.MustCompile(`(?m)^slots (\d+) (\d+)$`).FindStringSubmatch(out); m == nil || m[1] != "0" || m[2] != "0" {
		t.Errorf("chi-5 slot 0 and slot 1 counts %v, want 0; app output:\n%s", m, out)
	}
}

func TestBothChiPathsLinkedTogetherAreCountedByTheirOwnModules(t *testing.T) {
	app := buildEchoRule(t, toolBin, chi1BothDir(t, "both"), chi1Rule)
	done := func(got []payload) bool {
		o, n := chi1Endpoints(got)["GET /o/{id}"], chi5Endpoints(got)["GET /n/{id}"]
		return len(disabledIn(got)) > 0 || o != nil && n != nil && o.hits == 3 && n.hits == 5
	}
	got, out := runGinApp(t, app, done)
	if d := disabledIn(got); len(d) != 0 {
		t.Fatalf("disabled %v\n%s", d, out)
	}
	old := chi1Endpoints(got)
	if len(old) != 2 {
		t.Fatalf("chi-1 routes %v", old)
	}
	for k, w := range map[string]int64{"GET /o/{id}": 3, "GET /o/never": 0} {
		if e := old[k]; e == nil || e.hits != w || e.loc.Int(1) < 49152+2 || e.loc.Int(1) >= 49152+8192 {
			t.Errorf("chi-1 endpoint %q is %v, want %d hits in its own ids", k, e, w)
		}
	}
	checkChi5BothCounts(t, got)
	if m := regexp.MustCompile(`(?m)^slots (\d+) (\d+) (\d+) (\d+)$`).FindStringSubmatch(out); m == nil || m[1] != "0" || m[2] != "0" || m[3] != "0" || m[4] != "0" {
		t.Errorf("slot 0 and slot 1 counts %v, want 0 in each module; app output:\n%s", m, out)
	}
}
