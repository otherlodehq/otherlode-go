package exitweave

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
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

func input(t *testing.T, goroot, ln string) Input {
	t.Helper()
	return Input{
		Args:  []string{"-p", "internal/runtime/exithook", filepath.Join(goroot, "src", "internal", "runtime", "exithook", "hooks.go")},
		Files: []int{2}, Line: ln, Dir: t.TempDir(),
	}
}

func changedHooks(t *testing.T, in Input, from, to string) Input {
	t.Helper()
	src, err := os.ReadFile(in.Args[2])
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(src, []byte(from), []byte(to), 1)
	if bytes.Equal(changed, src) {
		t.Fatalf("%q is not in hooks.go", from)
	}
	dir := filepath.Join(t.TempDir(), "exithook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "hooks.go")
	if err := os.WriteFile(p, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	in.Args = slices.Clone(in.Args)
	in.Args[2] = p
	return in
}

func TestStoredBodiesMatchEveryInstalledRelease(t *testing.T) {
	roots := goroots(t)
	for version, root := range roots {
		in := input(t, root, line(version))
		res, err := Weave(in)
		if err != nil {
			t.Fatal(err)
		}
		if res.Reason != "" {
			t.Errorf("%s: %s", version, res.Reason)
			continue
		}
		if !slices.Equal(res.Args[:len(in.Args)], in.Args) {
			t.Errorf("%s: the received arguments changed: %v", version, res.Args)
		}
		var added []string
		for _, a := range res.Args[len(in.Args):] {
			added = append(added, filepath.Base(a))
		}
		if !slices.Equal(added, []string{"otherlode_exithook_add.go"}) {
			t.Errorf("%s: added files %v", version, added)
		}
		if reason := Match(filepath.Dir(in.Args[2]), line(version)); reason != "" {
			t.Errorf("%s: Match says %s", version, reason)
		}
	}
	if len(roots) == 0 {
		t.Skip("no Go installation to read")
	}
}

func TestTheAddedFilePushesALinknameToAdd(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()))
	res, err := Weave(in)
	if err != nil || res.Reason != "" {
		t.Fatalf("%v %q", err, res.Reason)
	}
	b, err := os.ReadFile(res.Args[len(res.Args)-1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "add.go", b, parser.AllErrors); err != nil {
		t.Fatalf("the added file does not parse: %v\n%s", err, b)
	}
	for _, want := range []string{"package exithook\n", "//go:linkname " + Seam + "\n", "func " + Seam + "(f func())", "Add(Hook{F: f, RunOnFailure: true})"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the added file lacks %q:\n%s", want, b)
		}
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
	if !slices.Equal(res.Args, in.Args) {
		t.Errorf("arguments %v, want %v", res.Args, in.Args)
	}
	if entries, _ := os.ReadDir(in.Dir); len(entries) != 0 {
		t.Errorf("an unwoven package got %d added files", len(entries))
	}
}

func TestAReleaseWithNoStoredBodiesLeavesExithookUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), "go1.99")
	unwoven(t, in, "no internal/runtime/exithook source for go1.99")
	if r := Match(filepath.Dir(in.Args[2]), "go1.99"); !strings.Contains(r, "go1.99") {
		t.Errorf("Match reason %q", r)
	}
}

func TestAChangedBodyOfAnyReadDeclarationLeavesExithookUnwoven(t *testing.T) {
	ln := line(runtime.Version())
	for _, c := range []struct{ decl, from, to string }{
		{"type Hook", "RunOnFailure bool", "RunOnFailure bool; Extra int"},
		{"func Add", "hooks = append(hooks, h)", "hooks = append(hooks, h); _ = 0"},
		{"func Run", "h.F()", "h.F(); _ = 0"},
		{"func Run", "Throw(\"exit hook invoked panic\")", "_ = 0"},
	} {
		t.Run(c.decl+" "+c.from, func(t *testing.T) {
			in := changedHooks(t, input(t, runtime.GOROOT(), ln), c.from, c.to)
			unwoven(t, in, "the body of "+c.decl+" in internal/runtime/exithook hooks.go does not match")
			if r := Match(filepath.Dir(in.Args[2]), ln); !strings.Contains(r, c.decl) {
				t.Errorf("Match reason %q", r)
			}
		})
	}
}

func TestADeclarationThatMovedStillMatches(t *testing.T) {
	in := changedHooks(t, input(t, runtime.GOROOT(), line(runtime.Version())), "// Add adds a new exit hook.\n", "// Add adds a hook.\n\n\n")
	res, err := Weave(in)
	if err != nil || res.Reason != "" {
		t.Fatalf("%v %q", err, res.Reason)
	}
}

func TestMissingHooksFileLeavesExithookUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()))
	in.Files = nil
	unwoven(t, in, "hooks.go is not among the files the compiler received")
	if r := Match(t.TempDir(), line(runtime.Version())); r == "" {
		t.Error("Match found hooks.go in an empty directory")
	}
}

func TestSourceThatDoesNotParseLeavesExithookUnwoven(t *testing.T) {
	in := changedHooks(t, input(t, runtime.GOROOT(), line(runtime.Version())), "package exithook", "package exithook }")
	unwoven(t, in, "does not parse")
}
