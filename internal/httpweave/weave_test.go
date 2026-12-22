package httpweave

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/surfacetest"
)

func goroots(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{runtime.Version(): runtime.GOROOT()}
	mod := os.Getenv("GOMODCACHE")
	if mod == "" {
		mod = filepath.Join(os.Getenv("HOME"), "go", "pkg", "mod")
	}
	dirs, _ := filepath.Glob(filepath.Join(mod, "golang.org", "toolchain@*"))
	for _, d := range dirs {
		if b, err := os.ReadFile(filepath.Join(d, "VERSION")); err == nil {
			v, _, _ := strings.Cut(string(b), "\n")
			out[v] = d
		}
	}
	return out
}

func line(version string) string {
	parts := strings.SplitN(strings.TrimPrefix(version, "go"), ".", 3)
	return "go" + parts[0] + "." + parts[1]
}

func input(t *testing.T, goroot, ln string, race bool) Input {
	t.Helper()
	dir := filepath.Join(goroot, "src", "net", "http")
	var args []string
	var files []int
	for _, f := range []string{"server.go", "pattern.go", "request.go", "csrf.go"} {
		files = append(files, len(args))
		args = append(args, filepath.Join(dir, f))
	}
	return Input{Args: args, Files: files, Line: ln, Race: race, Dir: t.TempDir(),
		Imports: func(string) bool { return true }}
}

func TestStoredBodiesMatchEveryInstalledRelease(t *testing.T) {
	roots := goroots(t)
	for version, root := range roots {
		for _, race := range []bool{false, true} {
			in := input(t, root, line(version), race)
			res, err := Weave(in)
			if err != nil {
				t.Fatal(err)
			}
			if res.Reason != "" {
				t.Errorf("%s race=%v: %s", version, race, res.Reason)
				continue
			}
			for i, a := range res.Args[:len(in.Args)] {
				orig, _ := os.ReadFile(in.Args[i])
				got, _ := os.ReadFile(a)
				if b := filepath.Base(a); b == "request.go" || b == "csrf.go" {
					if a != in.Args[i] {
						t.Errorf("%s: %s was edited", version, b)
					}
					continue
				}
				if a == in.Args[i] {
					t.Errorf("%s: %s was not edited", version, a)
					continue
				}
				if _, err := parser.ParseFile(token.NewFileSet(), a, got, parser.AllErrors); err != nil {
					t.Errorf("%s: edited %s does not parse: %v", version, filepath.Base(a), err)
				}
				if bytes.Count(got, []byte("\n")) != bytes.Count(orig, []byte("\n"))+1 {
					t.Errorf("%s: %s has a different number of lines", version, filepath.Base(a))
				}
				if !bytes.HasPrefix(got, []byte("//line "+in.Args[i]+":1\n")) {
					t.Errorf("%s: %s does not start with its line directive", version, filepath.Base(a))
				}
			}
			var names []string
			for _, a := range res.Args[len(in.Args):] {
				names = append(names, filepath.Base(a))
			}
			want := []string{"otherlode_http_types.go", "otherlode_http_table.go", "otherlode_http_glue.go"}
			if race {
				want = append(want, "otherlode_http_race.go")
			}
			if !slices.Equal(names, want) {
				t.Errorf("%s: added files %v, want %v", version, names, want)
			}
		}
	}
	if len(roots) == 0 {
		t.Skip("no Go installation to read")
	}
}

func TestEditsSitInsideTheNamedBodies(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	res, err := Weave(in)
	if err != nil || res.Reason != "" {
		t.Fatalf("%v %q", err, res.Reason)
	}
	for _, a := range res.Args[:len(in.Args)] {
		b, _ := os.ReadFile(a)
		switch filepath.Base(a) {
		case "otherlode_http_server.go":
			for _, s := range []string{
				"h, r.Pattern, r.pat, r.matches = mux.findHandler(r); if r.pat != nil { otherlodeHits[r.pat.otherlodeSlot]++ }\n",
				"h, p, otherlodep, _ := mux.findHandler(r); if otherlodep != nil { otherlodeHits[otherlodep.otherlodeSlot]++ }\n",
				"otherlodeRegister(pat, handler); mux.tree.addPattern(pat, handler)\n",
			} {
				if !strings.Contains(string(b), s) {
					t.Errorf("server.go lacks %q", s)
				}
			}
		case "otherlode_http_pattern.go":
			if !strings.Contains(string(b), "otherlodeSlot int32; loc ") {
				t.Errorf("pattern.go lacks the slot field")
			}
		}
	}
}

func TestARaceBuildCountsInANoraceFunction(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), true)
	res, _ := Weave(in)
	for _, a := range res.Args[:len(in.Args)] {
		if b, _ := os.ReadFile(a); strings.Contains(string(b), "otherlodeHits[") {
			t.Errorf("%s counts with a plain increment under -race", filepath.Base(a))
		}
	}
	race, _ := os.ReadFile(filepath.Join(in.Dir, "otherlode_http_race.go"))
	if !strings.Contains(string(race), "//go:norace\n//go:nosplit\nfunc otherlodeHit(") {
		t.Errorf("race file:\n%s", race)
	}
}

func unwoven(t *testing.T, in Input, wantReason string) {
	t.Helper()
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, wantReason) {
		t.Fatalf("reason %q, want it to hold %q", res.Reason, wantReason)
	}
	for i, a := range in.Args {
		if res.Args[i] != a {
			t.Errorf("argument %d changed from %s to %s", i, a, res.Args[i])
		}
	}
	var added []string
	for _, a := range res.Args[len(in.Args):] {
		added = append(added, filepath.Base(a))
	}
	if !slices.Equal(added, []string{"otherlode_http_types.go", "otherlode_http_stamp.go"}) {
		t.Errorf("added files %v", added)
	}
	stamp, _ := os.ReadFile(filepath.Join(in.Dir, "otherlode_http_stamp.go"))
	if !strings.Contains(string(stamp), "reason: "+strconv.Quote(res.Reason)) {
		t.Errorf("stamp:\n%s", stamp)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "stamp.go", stamp, parser.AllErrors); err != nil {
		t.Errorf("stamp does not parse: %v", err)
	}
}

func TestAnotherReleasesBodyLeavesNet_httpUnwoven(t *testing.T) {
	other := "go1.26"
	if line(runtime.Version()) == other {
		other = "go1.27"
	}
	in := input(t, runtime.GOROOT(), other, false)
	res, _ := Weave(in)
	if line(runtime.Version()) == "go1.26" || line(runtime.Version()) == "go1.27" {
		if !strings.Contains(res.Reason, "findHandler") || !strings.Contains(res.Reason, other) {
			t.Fatalf("reason %q", res.Reason)
		}
	}
}

func TestAReleaseWithNoStoredBodiesLeavesNet_httpUnwoven(t *testing.T) {
	unwoven(t, input(t, runtime.GOROOT(), "go1.99", false), "no net/http source for go1.99")
}

func TestAnImportTheCompileLacksLeavesNet_httpUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	in.Imports = func(p string) bool { return p != "reflect" }
	unwoven(t, in, "does not import reflect")
}

func TestAChangedBodyLeavesNet_httpUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	src, _ := os.ReadFile(in.Args[0])
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "http"), 0o755); err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(src, []byte("h, r.Pattern, r.pat, r.matches = mux.findHandler(r)"), []byte("h, r.Pattern, r.pat, r.matches = mux.findHandler(r) // patched"), 1)
	if bytes.Equal(changed, src) {
		t.Fatal("test source did not change")
	}
	p := filepath.Join(dir, "http", "server.go")
	os.WriteFile(p, changed, 0o644)
	in.Args[0] = p
	unwoven(t, in, "the body of (*ServeMux).ServeHTTP in net/http server.go does not match")
}

func TestMissingFilesLeaveNet_httpUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	in.Files = in.Files[:1]
	unwoven(t, in, "not among the files the compiler received")
}

func TestAChangedBodyOfAnyReadFunctionLeavesNet_httpUnwoven(t *testing.T) {
	ln := line(runtime.Version())
	for _, c := range []struct{ file, decl, described string }{
		{"server.go", "register", "(*ServeMux).register"},
		{"server.go", "Handle", "(*ServeMux).Handle"},
		{"server.go", "HandleFunc", "(*ServeMux).HandleFunc"},
		{"server.go", "func Handle", "func Handle"},
		{"server.go", "func HandleFunc", "func HandleFunc"},
		{"csrf.go", "CrossOriginProtection.AddInsecureBypassPattern", "(*CrossOriginProtection).AddInsecureBypassPattern"},
	} {
		t.Run(c.decl, func(t *testing.T) {
			in := input(t, runtime.GOROOT(), ln, false)
			want, err := golden.ReadFile("golden/" + ln + "/" + c.decl + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(t.TempDir(), "http")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for i, a := range in.Args {
				if filepath.Base(a) != c.file {
					continue
				}
				src, _ := os.ReadFile(a)
				changed := bytes.Replace(src, want, append(slices.Clone(want[:len(want)-1]), "\t_ = 0\n}"...), 1)
				if bytes.Equal(changed, src) {
					t.Fatal("test source did not change")
				}
				in.Args[i] = filepath.Join(dir, c.file)
				os.WriteFile(in.Args[i], changed, 0o644)
			}
			unwoven(t, in, "the body of "+c.described+" in net/http "+c.file+" does not match")
		})
	}
}

func TestARegistrationThatPanicsSwitchesNetHTTPOff(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	res, err := Weave(in)
	if err != nil || res.Reason != "" {
		t.Fatalf("%v %q", err, res.Reason)
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":   "module example.com/glue\n\ngo 1.26\n",
		"stubs.go": "package http\n\ntype pattern struct {\n\tstr           string\n\totherlodeSlot int32\n}\n\ntype Handler any\n\ntype HandlerFunc func()\n\nvar use121 bool\n",
		"glue_test.go": `package http

import "testing"

func TestRegister(t *testing.T) {
	otherlodeRegister(nil, nil)
	if _, state, detail := otherlodeRead(0); state != 3 || detail == "" {
		t.Fatalf("state %d detail %q", state, detail)
	}
}
`,
	}
	for _, a := range res.Args[len(in.Args):] {
		b, err := os.ReadFile(a)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(a)] = string(b)
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "-count=1", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestTheWeaveAddsNothingAnApplicationCanSee(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()), false)
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reason != "" {
		t.Fatal(res.Reason)
	}
	var before, after []string
	for _, i := range in.Files {
		before, after = append(before, in.Args[i]), append(after, res.Args[i])
	}
	after = append(after, res.Args[len(in.Args):]...)
	surfacetest.Check(t, before, after)
	surfacetest.CheckNoInitWork(t, before, after)
}
