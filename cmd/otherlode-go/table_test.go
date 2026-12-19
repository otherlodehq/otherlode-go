package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRuntimeVersion(t *testing.T) {
	cases := []struct {
		p    listed
		want string
	}{
		{listed{modVer: "v0.1.0"}, "v0.1.0"},
		{listed{modVer: "v0.1.0", replaced: true}, ""},
		{listed{modVer: "v0.1.0", replaced: true, replVer: "v0.2.0"}, "v0.2.0"},
		{listed{mainMod: true}, ""},
	}
	for _, tc := range cases {
		if got := runtimeVersion(tc.p); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.p, got, tc.want)
		}
	}
}

func TestUnwovenImportersAreTheOutOfScopePackagesThatImportOneInScope(t *testing.T) {
	r := rules{include: []string{"ex.com/m/app", "ex.com/m/x"}, exclude: []string{"ex.com/m/x/gen"}}
	pkgs := []listed{
		{path: "ex.com/m/app", imports: []string{"ex.com/m/x", "fmt"}},
		{path: "ex.com/m/x", imports: []string{"ex.com/m/q"}},
		{path: "ex.com/m/q", imports: []string{"ex.com/m/x [ex.com/m/x.test]"}},
		{path: "ex.com/m/x/gen", imports: []string{"ex.com/m/x"}},
		{path: "ex.com/m/r", imports: []string{"ex.com/m/q", "ex.com/m/xx"}},
		{path: "ex.com/m/main", imports: []string{"ex.com/m/app"}},
		{path: "net/http", std: true, imports: []string{"ex.com/m/x"}},
	}
	want := []string{"ex.com/m/main", "ex.com/m/q", "ex.com/m/x/gen"}
	if got := unwovenImporters(pkgs, r); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestAnExternalTestPackageOfAnInScopePackageIsNoUnwovenImporter(t *testing.T) {
	pkgs := []listed{
		{path: "ex.com/m/x", imports: []string{"fmt"}},
		{path: "ex.com/m/x_test", imports: []string{"ex.com/m/x"}, xtest: true},
		{path: "ex.com/m/y_test", imports: []string{"ex.com/m/x"}, xtest: true},
		{path: "ex.com/m/z_test", imports: []string{"ex.com/m/x"}},
	}
	want := []string{"ex.com/m/y_test", "ex.com/m/z_test"}
	if got := unwovenImporters(pkgs, rules{include: []string{"ex.com/m/x"}}); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func linkWarning(t *testing.T, linked string, testMain, runtime bool) string {
	t.Helper()
	dir := t.TempDir()
	archive := filepath.Join(dir, "main.a")
	data := scopeOpen + "example.com/lib" + scopeClose
	if testMain {
		data += testOpen + scopeClose
	}
	cfg := "packagefile example.com/lib=lib.a\n"
	if runtime {
		cfg += "packagefile " + runtimePath + "=rt.a\n"
	}
	cfgPath := filepath.Join(dir, "importcfg")
	if err := os.WriteFile(archive, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TOOLEXEC_IMPORTPATH", linked)
	t.Setenv(includeEnv, "example.com/lib")
	t.Setenv(excludeEnv, "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	err = checkLink([]string{"-importcfg", cfgPath, archive})
	os.Stderr = stderr
	w.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, rerr := r.Read(buf)
		b.Write(buf[:n])
		if rerr != nil {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestLinkWarnsAboutMissingRuntimeByTheTableTestFlag(t *testing.T) {
	cases := []struct {
		name     string
		linked   string
		testMain bool
		want     bool
	}{
		{"test main", "example.com/app.test", true, true},
		{"test main without the suffix", "example.com/app", true, true},
		{"production main with the suffix", "example.test/app.test", false, false},
		{"production main", "example.com/app", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Contains(linkWarning(t, tc.linked, tc.testMain, false), "does not import "+runtimePath)
			if got != tc.want {
				t.Fatalf("warned %v, want %v", got, tc.want)
			}
		})
	}
}
