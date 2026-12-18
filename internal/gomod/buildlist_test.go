package gomod

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mkdirs(t *testing.T, root string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func mustParse(t *testing.T, data string) *File {
	t.Helper()
	f, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestBuildList(t *testing.T) {
	root := t.TempDir()
	modRoot := filepath.Join(root, "main")
	cache := filepath.Join(root, "cache")
	mkdirs(t, root,
		"main/vendor/example.com/a",
		"cache/example.com/a@v1.0.0",
		"cache/github.com/!azure/sdk@v1.0.0-!r!c1",
		"cache/example.com/b@v1.0.0",
		"cache/example.com/b@v1.1.0",
		"cache/example.com/c/v2@v2.0.0",
		"cache/example.com/other/v3@v3.0.0",
		"local/b",
		"main/sub/c",
	)
	const head = "module example.com/main\ngo 1.21\n"
	cases := []struct {
		name, gomod string
		vendor      bool
		want        []Module
		reason      string
	}{
		{"cache", head + "require (\n example.com/a v1.0.0\n github.com/Azure/sdk v1.0.0-RC1\n)\n", false,
			[]Module{
				{"example.com/a", "v1.0.0", filepath.Join(cache, "example.com", "a@v1.0.0")},
				{"github.com/Azure/sdk", "v1.0.0-RC1", filepath.Join(cache, "github.com", "!azure", "sdk@v1.0.0-!r!c1")},
			}, ""},
		{"wildcard dir replace", head + "require example.com/b v1.0.0\nreplace example.com/b => ../local/b\n", false,
			[]Module{{"example.com/b", "v1.0.0", filepath.Join(root, "local", "b")}}, ""},
		{"wildcard replace applies to every version", head + "require example.com/b v1.1.0\nreplace example.com/b => ../local/b\n", false,
			[]Module{{"example.com/b", "v1.1.0", filepath.Join(root, "local", "b")}}, ""},
		{"versioned replace matches", head + "require example.com/b v1.0.0\nreplace example.com/b v1.0.0 => ../local/b\n", false,
			[]Module{{"example.com/b", "v1.0.0", filepath.Join(root, "local", "b")}}, ""},
		{"versioned replace does not match", head + "require example.com/b v1.1.0\nreplace example.com/b v1.0.0 => ../local/b\n", false,
			[]Module{{"example.com/b", "v1.1.0", filepath.Join(cache, "example.com", "b@v1.1.0")}}, ""},
		{"versioned wins", head + "require example.com/b v1.0.0\nreplace example.com/b => ./sub/c\nreplace example.com/b v1.0.0 => ../local/b\n", false,
			[]Module{{"example.com/b", "v1.0.0", filepath.Join(root, "local", "b")}}, ""},
		{"versioned wins listed first", head + "require example.com/b v1.0.0\nreplace example.com/b v1.0.0 => ../local/b\nreplace example.com/b => ./sub/c\n", false,
			[]Module{{"example.com/b", "v1.0.0", filepath.Join(root, "local", "b")}}, ""},
		{"relative to module root", head + "require example.com/c/v2 v2.0.0\nreplace example.com/c/v2 => ./sub/c\n", false,
			[]Module{{"example.com/c/v2", "v2.0.0", filepath.Join(modRoot, "sub", "c")}}, ""},
		{"absolute replace", head + "require example.com/c/v2 v2.0.0\nreplace example.com/c/v2 => " + filepath.Join(root, "local", "b") + "\n", false,
			[]Module{{"example.com/c/v2", "v2.0.0", filepath.Join(root, "local", "b")}}, ""},
		{"replace to module", head + "require example.com/c/v2 v2.0.0\nreplace example.com/c/v2 => example.com/other/v3 v3.0.0\n", false,
			[]Module{{"example.com/c/v2", "v2.0.0", filepath.Join(cache, "example.com", "other", "v3@v3.0.0")}}, ""},
		{"vendor", head + "require (\n example.com/a v1.0.0\n example.com/nopkg v1.0.0\n)\nreplace example.com/a => ../local/b\n", true,
			[]Module{
				{"example.com/a", "v1.0.0", filepath.Join(modRoot, "vendor", "example.com", "a")},
				{"example.com/nopkg", "v1.0.0", filepath.Join(modRoot, "vendor", "example.com", "nopkg")},
			}, ""},
		{"vendor mode needs no cache", head + "require example.com/zzz v1.0.0\n", true,
			[]Module{{"example.com/zzz", "v1.0.0", filepath.Join(modRoot, "vendor", "example.com", "zzz")}}, ""},
		{"no require lines", head, false, nil, ""},
		{"no go directive", "module example.com/main\nrequire example.com/a v1.0.0\n", false, nil, "go.mod has no go directive"},
		{"go below 1.17", "module example.com/main\ngo 1.16\n", false, nil, "go.mod says go 1.16, below 1.17"},
		{"go below 1.17 in vendor mode", "module example.com/main\ngo 1.16\n", true, nil, "go.mod says go 1.16, below 1.17"},
		{"go 1.17rc1", "module example.com/main\ngo 1.17rc1\n", false, nil, "go.mod says go 1.17rc1, below 1.17"},
		{"go 1.17", "module example.com/main\ngo 1.17\n", false, nil, ""},
		{"go 1.9", "module example.com/main\ngo 1.9\n", false, nil, "go.mod says go 1.9, below 1.17"},
		{"exclude of another version", head + "require example.com/a v1.0.0\nexclude example.com/a v0.9.0\n", false,
			[]Module{{"example.com/a", "v1.0.0", filepath.Join(cache, "example.com", "a@v1.0.0")}}, ""},
		{"exclude of a module not required", head + "exclude example.com/q v0.9.0\n", false, nil, ""},
		{"exclude of the required version", head + "require example.com/a v1.0.0\nexclude example.com/a v1.0.0\n", false, nil, "go.mod excludes example.com/a@v1.0.0, which it requires"},
		{"exclude of the required version in vendor mode", head + "require example.com/a v1.0.0\nexclude example.com/a v1.0.0\n", true, nil, "go.mod excludes example.com/a@v1.0.0, which it requires"},
		{"module missing", head + "require example.com/a v1.5.0\n", false, nil, "example.com/a@v1.5.0 is not in the module cache"},
		{"replace dir missing", head + "require example.com/a v1.0.0\nreplace example.com/a => ../nowhere\n", false, nil, "replace directory"},
		{"replace module missing", head + "require example.com/a v1.0.0\nreplace example.com/a => example.com/q v1.0.0\n", false, nil, "example.com/q@v1.0.0 is not in the module cache"},
		{"bad path", head + "require nodot v1.0.0\n", false, nil, "malformed module path"},
		{"bad vendor path", head + "require ../../x v1.0.0\n", true, nil, "malformed module path"},
		{"conflicting replace", head + "require example.com/a v1.0.0\nreplace example.com/a => ../local/b\nreplace example.com/a => ./sub/c\n", false, nil, "replaces example.com/a twice"},
		{"same version twice", head + "require example.com/a v1.0.0\nrequire example.com/a v1.0.0\n", false, nil, "requires example.com/a more than once"},
		{"own module", head + "require example.com/main v1.0.0\n", false, nil, "requires its own module example.com/main"},
		{"two versions", head + "require example.com/a v1.0.0\nrequire example.com/a v1.1.0\n", false, nil, "requires example.com/a more than once"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := Parse([]byte(tc.gomod))
			if err != nil {
				if !IsPostParse(err) {
					t.Fatal(err)
				}
				f = &File{Go: "1.21", Require: []Require{{"example.com/a", "v1.0.0", false}},
					Replace: []Replace{{"example.com/a", "", "../local/b", ""}, {"example.com/a", "", "./sub/c", ""}}}
			}
			got, reason := BuildList(f, modRoot, cache, tc.vendor)
			if tc.reason == "" && reason != "" || !strings.Contains(reason, tc.reason) {
				t.Fatalf("reason = %q, want %q", reason, tc.reason)
			}
			if tc.reason != "" {
				if got != nil {
					t.Errorf("list = %v with a reason", got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("list = %+v\nwant   %+v", got, tc.want)
			}
		})
	}
}

func TestBuildListAgainstGoModDownload(t *testing.T) {
	main, cache := os.Getenv("OTHERLODE_GOMOD_MAIN"), os.Getenv("OTHERLODE_GOMOD_CACHE")
	if main == "" || cache == "" {
		t.Skip("OTHERLODE_GOMOD_MAIN and OTHERLODE_GOMOD_CACHE are not set")
	}
	data, err := os.ReadFile(filepath.Join(main, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	f := mustParse(t, string(data))
	f.Exclude = nil
	list, reason := BuildList(f, main, cache, false)
	if reason != "" {
		t.Fatal(reason)
	}
	args := []string{"mod", "download", "-json"}
	for _, m := range list {
		args = append(args, m.Path+"@"+m.Version)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = main
	cmd.Env = append(os.Environ(), "GOMODCACHE="+cache, "GOFLAGS=", "GOPROXY=off", "GOTOOLCHAIN=local")
	out, _ := cmd.Output()
	dec := json.NewDecoder(strings.NewReader(string(out)))
	dirs := map[string]string{}
	for dec.More() {
		var r struct{ Path, Version, Dir, Error string }
		if err := dec.Decode(&r); err != nil {
			t.Fatal(err)
		}
		if r.Error != "" {
			t.Fatalf("go mod download: %s", r.Error)
		}
		dirs[r.Path+"@"+r.Version] = r.Dir
	}
	for _, m := range list {
		if want := dirs[m.Path+"@"+m.Version]; m.Dir != want {
			t.Errorf("%s@%s: Dir = %q, go command says %q", m.Path, m.Version, m.Dir, want)
		}
	}
	t.Logf("compared %d modules", len(list))
}

func TestBuildListRefusesAPartlyExtractedModule(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	mkdirs(t, root, "main", "cache/example.com/!azure@v1.0.0", "cache/cache/download/example.com/!azure/@v")
	partial := filepath.Join(cache, "cache", "download", "example.com", "!azure", "@v", "v1.0.0.partial")
	if err := os.WriteFile(partial, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := mustParse(t, "module example.com/main\n\ngo 1.21\n\nrequire example.com/Azure v1.0.0\n")
	if _, reason := BuildList(f, filepath.Join(root, "main"), cache, false); !strings.Contains(reason, "partly extracted") {
		t.Fatalf("reason %q", reason)
	}
	if _, reason := BuildList(f, filepath.Join(root, "main"), cache, true); reason != "" {
		t.Fatalf("vendor mode reads no cache, reason %q", reason)
	}
}

func TestBuildListTakesAModulePathWithNoDotInVendorMode(t *testing.T) {
	root := t.TempDir()
	f := mustParse(t, "module example.com/main\n\ngo 1.21\n\nrequire mylib v0.0.0\n\nreplace mylib => ../mylib\n")
	list, reason := BuildList(f, filepath.Join(root, "main"), "", true)
	if reason != "" || len(list) != 1 || list[0].Dir != filepath.Join(root, "main", "vendor", "mylib") {
		t.Fatalf("list %v reason %q", list, reason)
	}
	for _, bad := range []string{"../x", "a/../b", "/abs"} {
		f.Require[0].Path = bad
		if _, reason := BuildList(f, filepath.Join(root, "main"), "", true); reason == "" {
			t.Errorf("%s: no reason", bad)
		}
	}
}

func TestBuildListReplaceDirectoriesAgainstGoList(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	root := t.TempDir()
	for _, d := range []string{"one", "two", "three"} {
		mkdirs(t, root, d)
		if err := os.WriteFile(filepath.Join(root, d, "go.mod"), []byte("module example.com/"+d+"\n\ngo 1.21\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"wildcard":             "require example.com/one v1.0.0\nreplace example.com/one => ../one\n",
		"versioned":            "require example.com/one v1.0.0\nreplace example.com/one v1.0.0 => ../two\n",
		"versioned first":      "require example.com/one v1.0.0\nreplace example.com/one v1.0.0 => ../two\nreplace example.com/one => ../three\n",
		"versioned last":       "require example.com/one v1.0.0\nreplace example.com/one => ../three\nreplace example.com/one v1.0.0 => ../two\n",
		"other version":        "require example.com/one v1.0.0\nreplace example.com/one v1.1.0 => ../two\nreplace example.com/one => ../three\n",
		"absolute":             "require example.com/one v1.0.0\nreplace example.com/one => " + filepath.Join(root, "two") + "\n",
		"dot dot inside":       "require example.com/one v1.0.0\nreplace example.com/one => ./../three\n",
		"upper case path":      "require example.com/One v1.0.0\nreplace example.com/One => ../one\n",
		"two modules":          "require (\n\texample.com/one v1.0.0\n\texample.com/two v1.2.3\n)\nreplace (\n\texample.com/one => ../three\n\texample.com/two v1.2.3 => ../two\n)\n",
		"main module replaced": "require example.com/one v1.0.0\nreplace example.com/one => ../one\nreplace example.com/main => ../two\n",
	} {
		t.Run(name, func(t *testing.T) {
			main := filepath.Join(root, "main")
			mkdirs(t, root, "main")
			gomod := "module example.com/main\n\ngo 1.21\n\n" + body
			if err := os.WriteFile(filepath.Join(main, "go.mod"), []byte(gomod), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{with .Replace}}{{.Dir}}{{end}}", "all")
			cmd.Dir = main
			cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOPROXY=off", "GOWORK=off")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("go list: %v\n%s", err, out)
			}
			want := map[string]string{}
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n")[1:] {
				path, dir, _ := strings.Cut(line, " ")
				want[path] = dir
			}
			list, reason := BuildList(mustParse(t, gomod), main, filepath.Join(root, "nocache"), false)
			if reason != "" {
				t.Fatal(reason)
			}
			got := map[string]string{}
			for _, m := range list {
				got[m.Path] = m.Dir
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("BuildList %v, go list %v", got, want)
			}
		})
	}
}
