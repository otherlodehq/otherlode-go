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
	if !slices.Equal(res.Args[:len(in.Args)], in.Args) || len(res.Args) != len(in.Args)+1 {
		t.Fatalf("arguments %v, want %v and one added file", res.Args, in.Args)
	}
	b, err := os.ReadFile(res.Args[len(res.Args)-1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "stamp.go", b, parser.AllErrors); err != nil {
		t.Fatalf("the stamp does not parse: %v\n%s", err, b)
	}
	if !strings.Contains(string(b), "//go:linkname "+Seam+"\n") || strings.Contains(string(b), "Add(Hook") {
		t.Errorf("stamp:\n%s", b)
	}
	if got := Note(b); got != res.Reason {
		t.Errorf("the stamp's note is %q, want %q", got, res.Reason)
	}
}

func TestAReleaseWithNoStoredBodiesLeavesExithookUnwoven(t *testing.T) {
	unwoven(t, input(t, runtime.GOROOT(), "go1.99"), "no internal/runtime/exithook source for go1.99")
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

func TestAFileUnderAnotherNameLeavesExithookUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()))
	dir := filepath.Join(t.TempDir(), "exithook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile(in.Args[2])
	in.Args = slices.Clone(in.Args)
	in.Args[2] = filepath.Join(dir, "hooks.cover.go")
	os.WriteFile(in.Args[2], src, 0o644)
	unwoven(t, in, "hooks.go is not among the files the compiler received")
}

func TestMissingHooksFileLeavesExithookUnwoven(t *testing.T) {
	in := input(t, runtime.GOROOT(), line(runtime.Version()))
	in.Files = nil
	unwoven(t, in, "hooks.go is not among the files the compiler received")
}

func TestSourceThatDoesNotParseLeavesExithookUnwoven(t *testing.T) {
	in := changedHooks(t, input(t, runtime.GOROOT(), line(runtime.Version())), "package exithook", "package exithook }")
	unwoven(t, in, "does not parse")
}

func TestAMatchedPackageHasNoNote(t *testing.T) {
	res, _ := Weave(input(t, runtime.GOROOT(), line(runtime.Version())))
	b, _ := os.ReadFile(res.Args[len(res.Args)-1])
	if Note(b) != "" {
		t.Errorf("note %q", Note(b))
	}
}
