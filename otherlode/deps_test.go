package otherlode

import (
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
)

func mod(path, version string) *debug.Module { return &debug.Module{Path: path, Version: version} }

func replaced(path, version, rpath, rversion string) *debug.Module {
	return &debug.Module{Path: path, Version: version, Replace: &debug.Module{Path: rpath, Version: rversion}}
}

func buildInfo(main string, deps ...*debug.Module) *debug.BuildInfo {
	return &debug.BuildInfo{Path: main + "/cmd/app", Main: debug.Module{Path: main}, Deps: deps}
}

func depNames(m *modules) []string {
	var out []string
	for _, d := range m.deps {
		out = append(out, d.module)
	}
	return out
}

func TestDependenciesExcludeMainScopeAndAgent(t *testing.T) {
	bi := buildInfo("example.com/app",
		mod("example.com/lib", "v1.0.0"),
		mod("example.com/inscope", "v1.2.0"),
		mod("go.otherlode.dev/go", "v0.3.0"),
		mod("golang.org/x/sys", "v0.1.0"),
	)
	bi.Deps = append(bi.Deps, &debug.Module{Path: "example.com/app", Version: "(devel)"})
	m := readModules(bi, []string{"example.com/app/cmd", "example.com/inscope/pkg"}, "")
	if got := depNames(m); !slices.Equal(got, []string{"example.com/lib", "golang.org/x/sys"}) {
		t.Fatalf("dependencies %q", got)
	}
	for i, d := range m.deps {
		if d.id != int32(i+1) {
			t.Errorf("dependency %d has id %d", i, d.id)
		}
	}
}

func TestNestedModulesDecideWhichIsADependency(t *testing.T) {
	deps := []*debug.Module{mod("example.com/a", "v1.0.0"), mod("example.com/a/b", "v1.0.0")}
	inner := readModules(buildInfo("example.com/app", deps...), []string{"example.com/a/b/x"}, "")
	if got := depNames(inner); !slices.Equal(got, []string{"example.com/a"}) {
		t.Errorf("inner holds the package: dependencies %q", got)
	}
	outer := readModules(buildInfo("example.com/app", deps...), []string{"example.com/a/y"}, "")
	if got := depNames(outer); !slices.Equal(got, []string{"example.com/a/b"}) {
		t.Errorf("outer holds the package: dependencies %q", got)
	}
	if got := inner.dependencyOf("example.com/a/b/x"); got != 0 {
		t.Errorf("in-scope module maps to %d", got)
	}
}

func TestDependencyIdentityAndLocation(t *testing.T) {
	home := "/home/al"
	for _, c := range []struct {
		name         string
		m            *debug.Module
		version, loc string
	}{
		{"plain", mod("example.com/p", "v1.2.3"), "v1.2.3", "example.com/p@v1.2.3"},
		{"versioned replacement", replaced("example.com/r", "v1.0.0", "example.com/fork", "v1.5.0"), "v1.5.0", "example.com/r => example.com/fork@v1.5.0"},
		{"directory replacement", replaced("example.com/d", "v0.0.0", "../dep", ""), "", "example.com/d => ../dep"},
		{"directory replacement marked devel", replaced("example.com/d", "v0.0.0", "../dep", "(devel)"), "", "example.com/d => ../dep"},
		{"home replacement", replaced("example.com/h", "v0.0.0", "/home/al/src/dep", ""), "", "example.com/h => ~/src/dep"},
		{"home itself", replaced("example.com/h", "v0.0.0", "/home/al", ""), "", "example.com/h => ~"},
		{"other home prefix", replaced("example.com/h", "v0.0.0", "/home/alice/x", ""), "", "example.com/h => /home/alice/x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := readModules(buildInfo("example.com/app", c.m), nil, home)
			if len(m.deps) != 1 {
				t.Fatalf("dependencies %v", m.deps)
			}
			d := m.deps[0]
			if d.module != c.m.Path || d.version != c.version || d.location != c.loc {
				t.Errorf("got %q %q %q, want %q %q %q", d.module, d.version, d.location, c.m.Path, c.version, c.loc)
			}
		})
	}
}

func TestHomeAtTheRootRewritesNothing(t *testing.T) {
	m := readModules(buildInfo("example.com/app", replaced("example.com/h", "v0.0.0", "/src/dep", "")), nil, "/")
	if got := m.deps[0].location; got != "example.com/h => /src/dep" {
		t.Errorf("location %q", got)
	}
	m = readModules(buildInfo("example.com/app", replaced("example.com/h", "v0.0.0", "/home/al/dep", "")), nil, "/home/al/")
	if got := m.deps[0].location; got != "example.com/h => ~/dep" {
		t.Errorf("home with a trailing separator: location %q", got)
	}
}

func TestPathsMapToTheLongestModule(t *testing.T) {
	bi := buildInfo("example.com",
		mod("example.com/lib", "v1.0.0"),
		mod("example.com/lib/sub", "v1.0.0"),
		mod("other.org/x", "v1.0.0"),
	)
	bi.Main.Path = "example.com"
	m := readModules(bi, nil, "")
	byID := func(p string) string {
		id := m.dependencyOf(p)
		if id == 0 {
			return ""
		}
		return m.deps[id-1].module
	}
	for path, want := range map[string]string{
		"example.com/lib":          "example.com/lib",
		"example.com/lib/x/y":      "example.com/lib",
		"example.com/lib/sub/z":    "example.com/lib/sub",
		"example.com/library":      "",
		"example.com/app/pkg":      "",
		"example.com":              "",
		"other.org/x/y":            "other.org/x",
		"other.org/xx":             "",
		"unknown.net/mod":          "",
		"go.otherlode.dev/go/test": "",
	} {
		if got := byID(path); got != want {
			t.Errorf("%s maps to %q, want %q", path, got, want)
		}
	}
}

func TestMainModuleLongerThanADependencyWins(t *testing.T) {
	bi := buildInfo("example.com/app", mod("example.com", "v1.0.0"))
	m := readModules(bi, nil, "")
	if id := m.dependencyOf("example.com/app/x"); id != 0 {
		t.Errorf("a path under the main module maps to dependency %d", id)
	}
	if id := m.dependencyOf("example.com/other"); id != 1 {
		t.Errorf("a path under the dependency maps to %d", id)
	}
}

func TestNewRunWritesTheHomeFolderAsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	bi := buildInfo("example.com/app", replaced("example.com/lib", "v1.0.0", home+"/src/lib", ""))
	r := newRun(&linkedTable{format: tableFormat}, resource{}, (&fakeSink{}).send, func() int64 { return 1 }, func(string) {}, bi)
	if len(r.deps) != 1 || r.deps[0].location != "example.com/lib => ~/src/lib" {
		t.Fatalf("dependencies %+v", r.deps)
	}
}

func TestTheModuleRequiresNothing(t *testing.T) {
	b, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 0 && strings.HasPrefix(f[0], "require") {
			t.Errorf("go.mod holds %q, and every build that links the runtime would take it", line)
		}
	}
}
