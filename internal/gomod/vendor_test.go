package gomod

import (
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func goCmd(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func vendorFixture(t *testing.T, goVersion string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"depa/go.mod":   "module example.com/depa\n\ngo 1.21\n",
		"depa/a.go":     "package depa\n\nconst X = 1\n",
		"depb/go.mod":   "module example.com/depb\n\ngo 1.21\n",
		"depb/b.go":     "package depb\n\nconst Y = 1\n",
		"depb/sub/s.go": "package sub\n\nconst Z = 1\n",
		"depc/go.mod":   "module example.com/depc\n\ngo 1.21\n",
		"depc/c.go":     "package depc\n",
		"main/main.go":  "package main\n\nimport (\n\t\"example.com/depa\"\n\t\"example.com/depb/sub\"\n)\n\nfunc main() { _ = depa.X + sub.Z }\n",
		"main/go.mod": "module example.com/main\n\ngo 1.21\n\nrequire (\n\texample.com/depa v1.0.0\n\texample.com/depb v1.2.0 // indirect\n\texample.com/depc v0.1.0\n)\n\n" +
			"replace example.com/depa => ../depa\n\nreplace example.com/depb v1.2.0 => ../depb\n\nreplace example.com/depc => ../depc\n",
	})
	main := filepath.Join(root, "main")
	if out, err := goCmd(t, main, "mod", "vendor"); err != nil {
		t.Fatalf("go mod vendor: %v\n%s", err, out)
	}
	if goVersion != "1.21" {
		gomod := strings.Replace(readFile(t, filepath.Join(main, "go.mod")), "go 1.21", "go "+goVersion, 1)
		writeFiles(t, main, map[string]string{"go.mod": gomod})
	}
	return main
}

func readVendorPair(t *testing.T, main string) (*File, *ModulesTxt) {
	t.Helper()
	gm, err := os.ReadFile(filepath.Join(main, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(gm)
	if err != nil {
		t.Fatal(err)
	}
	mt, err := os.ReadFile(filepath.Join(main, "vendor", "modules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return f, ParseModulesTxt(mt)
}

func TestCheckVendorAcceptsGoModVendorOutput(t *testing.T) {
	main := vendorFixture(t, "1.21")
	f, txt := readVendorPair(t, main)
	pkgs, reason := CheckVendor(f, txt)
	if reason != "" {
		t.Fatalf("reason = %q", reason)
	}
	want := map[string][]string{
		"example.com/depa": {"example.com/depa"},
		"example.com/depb": {"example.com/depb/sub"},
		"example.com/depc": nil,
	}
	if !reflect.DeepEqual(pkgs, want) {
		t.Errorf("packages = %v, want %v", pkgs, want)
	}
	list, reason := BuildList(f, main, "", true)
	if reason != "" || len(list) != 3 || list[1].Dir != filepath.Join(main, "vendor", "example.com", "depb") {
		t.Errorf("BuildList = %v, %q", list, reason)
	}
	if !VendorMode(f.Go, "", true) {
		t.Error("vendor mode is off for go 1.21 with a vendor directory")
	}
}

func TestParseModulesTxt(t *testing.T) {
	txt := ParseModulesTxt([]byte("# example.com/a v1.0.0\n## explicit; go 1.21\nexample.com/a\nexample.com/a/b\n" +
		"# example.com/c v1.2.0 => ../c\n## explicit\n" +
		"# example.com/d v1.0.0 => example.com/e v1.1.0\nexample.com/d\n" +
		"# example.com/f => ./f\n" +
		"# short\n# example.com/g notaversion\nexample.com/ignored\n" +
		"# example.com/h v1.0.0 => a b c d\n"))
	want := []*VendorModule{
		{Path: "example.com/a", Version: "v1.0.0", Explicit: true, GoVersion: "1.21", Packages: []string{"example.com/a", "example.com/a/b"}},
		{Path: "example.com/c", Version: "v1.2.0", Explicit: true, Replaced: true, ReplacePath: "../c"},
		{Path: "example.com/d", Version: "v1.0.0", Replaced: true, ReplacePath: "example.com/e", ReplaceVersion: "v1.1.0", Packages: []string{"example.com/d"}},
		{Path: "example.com/f", Replaced: true, ReplacePath: "./f"},
		{Path: "example.com/h", Version: "v1.0.0"},
	}
	if !reflect.DeepEqual(txt.Modules, want) {
		for i, m := range txt.Modules {
			t.Logf("got  %d %+v", i, *m)
		}
		t.Errorf("modules differ")
	}
	if txt.Workspace {
		t.Error("Workspace set")
	}
	if !ParseModulesTxt([]byte("## workspace\n# example.com/a v1.0.0\n")).Workspace {
		t.Error("Workspace not set")
	}
}

func TestCheckVendorReasons(t *testing.T) {
	const gomod = "module example.com/main\ngo 1.21\nrequire (\n\texample.com/a v1.0.0\n\texample.com/b v1.1.0 // indirect\n)\nreplace example.com/a => ../a\n"
	good := "# example.com/a v1.0.0 => ../a\n## explicit; go 1.21\nexample.com/a\n# example.com/b v1.1.0\n## explicit; go 1.21\nexample.com/b\n# example.com/a => ../a\n"
	cases := []struct {
		name, gomod, txt, want string
	}{
		{"consistent", gomod, good, ""},
		{"not explicit", gomod, strings.Replace(good, "## explicit; go 1.21\nexample.com/b", "example.com/b", 1), "example.com/b@v1.1.0: is explicitly required in go.mod, but not marked as explicit"},
		{"version differs", gomod, strings.ReplaceAll(good, "v1.1.0", "v1.2.0"), "example.com/b@v1.1.0: is explicitly required"},
		{"replace missing", gomod, strings.ReplaceAll(good, " => ../a", ""), "is replaced in go.mod, but not marked as replaced"},
		{"replace differs", gomod, strings.Replace(good, "# example.com/a => ../a", "# example.com/a => ../x", 1), "is replaced by ../a in go.mod, but marked as replaced by ../x"},
		{"explicit not required", strings.Replace(gomod, "\texample.com/b v1.1.0 // indirect\n", "", 1), good, "example.com/b@v1.1.0: is marked as explicit in vendor/modules.txt, but not explicitly required in go.mod"},
		{"replaced in txt only", strings.Replace(gomod, "replace example.com/a => ../a\n", "", 1), good, "is marked as replaced in vendor/modules.txt, but not replaced in go.mod"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := Parse([]byte(tc.gomod))
			if err != nil {
				t.Fatal(err)
			}
			_, reason := CheckVendor(f, ParseModulesTxt([]byte(tc.txt)))
			if tc.want == "" && reason != "" || !strings.Contains(reason, tc.want) {
				t.Errorf("reason = %q, want %q", reason, tc.want)
			}
		})
	}
}

func TestCheckVendorMutationsAgainstGoCommand(t *testing.T) {
	type pair struct{ from, to string }
	gomodEdits := []pair{
		{"v1.0.0", "v1.0.1"}, {"v1.2.0", "v1.3.0"}, {"v0.1.0", "v0.2.0"}, {" // indirect", ""},
		{"replace example.com/depa => ../depa", "replace example.com/depa => ../depc"},
		{"replace example.com/depb v1.2.0 => ../depb", "replace example.com/depb => ../depb"},
		{"replace example.com/depb v1.2.0 => ../depb", "replace example.com/depb v1.2.0 => ../depc"},
		{"replace example.com/depc => ../depc", ""},
		{"\texample.com/depc v0.1.0\n", ""},
		{"\texample.com/depb v1.2.0 // indirect\n", ""},
		{"example.com/depc v0.1.0\n", "example.com/depc v0.1.0\n\texample.com/depe v1.0.0\n"},
		{"replace example.com/depc => ../depc", "replace example.com/depc => ../depc\n\nreplace example.com/depe => ../depa\n"},
		{"replace example.com/depc => ../depc", "replace example.com/depc => ../depc\n\nreplace example.com/main => ../depa\n"},
		{"go 1.21", "go 1.13"}, {"go 1.21", "go 1.14"}, {"go 1.13", "go 1.21"},
	}
	txtEdits := []pair{
		{"## explicit; go 1.21\nexample.com/depa", "## go 1.21\nexample.com/depa"},
		{"## explicit; go 1.21\nexample.com/depb/sub", "example.com/depb/sub"},
		{"## explicit; go 1.21\n# example.com/depa", "# example.com/depa"},
		{"# example.com/depa v1.0.0 => ../depa", "# example.com/depa v1.0.0"},
		{"# example.com/depb v1.2.0 => ../depb", "# example.com/depb v1.2.0 => ../depc"},
		{"# example.com/depb v1.2.0 => ../depb", "# example.com/depb v1.2.1 => ../depb"},
		{"# example.com/depb v1.2.0 => ../depb", "# example.com/depb v1.2.0 => example.com/x v1.0.0"},
		{"# example.com/depa => ../depa\n", ""},
		{"# example.com/depa => ../depa\n", "# example.com/depa => ../depb\n"},
		{"# example.com/depc => ../depc\n", "# example.com/depe => ../depc\n"},
		{"# example.com/depc v0.1.0 => ../depc\n", "# example.com/depc v0.1.0 => ../depc\nexample.com/depc\n"},
		{"example.com/depa\n", ""},
		{"# example.com/depa => ../depa\n", "# example.com/depa => ../depa\n# example.com/main => ../depa\n"},
		{"# example.com/depa => ../depa\n", "# example.com/main => ../depa\n# example.com/depa => ../depa\n"},
		{"# example.com/depc v0.1.0 => ../depc", "# example.com/depc v0.1.1 => ../depc"},
		{"# example.com/depa v1.0.0", "# example.com/depa v1.0.1"},
		{"## explicit; go 1.21\nexample.com/depb/sub", "## explicit; go 1.21\n## explicit\nexample.com/depb/sub"},
	}
	rounds, _ := strconv.Atoi(os.Getenv("OTHERLODE_GOMOD_ROUNDS"))
	if rounds == 0 {
		rounds = 120
	}
	rng := rand.New(rand.NewSource(1))
	var compared, accepted int
	for _, goVersion := range []string{"1.21", "1.13"} {
		main := vendorFixture(t, goVersion)
		gomod0, _ := os.ReadFile(filepath.Join(main, "go.mod"))
		txt0, _ := os.ReadFile(filepath.Join(main, "vendor", "modules.txt"))
		for i := 0; i < rounds; i++ {
			gomod, txt := string(gomod0), string(txt0)
			for n := 1 + rng.Intn(2); n > 0; n-- {
				if rng.Intn(2) == 0 {
					e := gomodEdits[rng.Intn(len(gomodEdits))]
					gomod = strings.Replace(gomod, e.from, e.to, 1)
				} else {
					e := txtEdits[rng.Intn(len(txtEdits))]
					txt = strings.Replace(txt, e.from, e.to, 1)
				}
			}
			writeFiles(t, main, map[string]string{"go.mod": gomod, "vendor/modules.txt": txt})
			out, err := goCmd(t, main, "list", "-m", "-mod=vendor")
			f, perr := Parse([]byte(gomod))
			if perr != nil {
				continue
			}
			_, reason := CheckVendor(f, ParseModulesTxt([]byte(txt)))
			switch {
			case err == nil:
				compared++
				accepted++
				if reason != "" {
					t.Errorf("go accepts, CheckVendor says %q\ngo.mod:\n%s\nmodules.txt:\n%s", reason, gomod, txt)
				}
			case strings.Contains(out, "inconsistent vendoring"):
				compared++
				if reason == "" {
					t.Errorf("go rejects, CheckVendor accepts\n%s\ngo.mod:\n%s\nmodules.txt:\n%s", out, gomod, txt)
				}
			}
		}
	}
	t.Logf("compared %d mutated pairs, go accepted %d", compared, accepted)
	if compared < rounds {
		t.Errorf("only %d comparisons ran", compared)
	}
}

func TestVendorMode(t *testing.T) {
	cases := []struct {
		goVersion, flag string
		dir, want       bool
	}{
		{"1.21", "vendor", false, true},
		{"1.13", "vendor", false, true},
		{"1.21", "mod", true, false},
		{"1.21", "readonly", true, false},
		{"1.21", "", true, true},
		{"1.21", "", false, false},
		{"1.14", "", true, true},
		{"1.13", "", true, false},
		{"1.13.5", "", true, false},
		{"1.14rc1", "", true, false},
		{"", "", true, false},
		{"1.24.0", "", true, true},
	}
	for _, tc := range cases {
		if got := VendorMode(tc.goVersion, tc.flag, tc.dir); got != tc.want {
			t.Errorf("VendorMode(%q, %q, %v) = %v", tc.goVersion, tc.flag, tc.dir, got)
		}
	}
}

func TestVendorModeAgainstGoCommand(t *testing.T) {
	for _, goVersion := range []string{"1.21", "1.14", "1.13", "1.14rc1"} {
		main := vendorFixture(t, goVersion)
		out, err := goCmd(t, main, "list", "-f", "{{.Dir}}", "example.com/depa")
		got := err == nil && strings.Contains(out, "vendor")
		if want := VendorMode(goVersion, "", true); got != want {
			t.Errorf("go %s: go command vendor = %v (%s), VendorMode = %v", goVersion, got, strings.TrimSpace(out), want)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCheckVendorOnVendoredCorpus(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	n := 0
	for _, root := range corpusRoots(t) {
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != "modules.txt" || filepath.Base(filepath.Dir(path)) != "vendor" {
				return nil
			}
			main := filepath.Dir(filepath.Dir(path))
			gm, err := os.ReadFile(filepath.Join(main, "go.mod"))
			if err != nil {
				return nil
			}
			f, err := Parse(gm)
			if err != nil {
				t.Errorf("%s: %v", main, err)
				return nil
			}
			txt, _ := os.ReadFile(path)
			pkgs, reason := CheckVendor(f, ParseModulesTxt(txt))
			out, goErr := goCmd(t, main, "list", "-m", "-mod=vendor")
			if goErr != nil && strings.Contains(out, "requires go >=") {
				return nil
			}
			if (goErr == nil) != (reason == "") {
				t.Errorf("%s: go command error %v (%s), CheckVendor reason %q", main, goErr, out, reason)
			}
			if reason == "" && len(pkgs) == 0 {
				t.Errorf("%s: no packages read", main)
			}
			n++
			return nil
		})
	}
	t.Logf("checked %d vendored modules", n)
}
