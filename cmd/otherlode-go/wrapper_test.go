package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestListFlags(t *testing.T) {
	got := listFlags([]string{"-o", "app", "-tags", "a,b", "--mod=vendor", "-modfile=x.mod", "-race", "-msan=false", "--asan", "-racex", ".", "-args", "-tags=no", "-race"})
	if want := []string{"-tags=a,b", "-mod=vendor", "-modfile=x.mod", "-race", "-msan=false", "-asan"}; !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestGoArgs(t *testing.T) {
	for _, c := range []struct {
		self string
		args []string
		want []string
	}{
		{"/bin/ol", []string{"-o", "app", "."}, []string{"build", "-toolexec=/bin/ol --otherlode-wrapped", "-o", "app", "."}},
		{"/bin/ol", []string{"-C", "sub", "."}, []string{"build", "-C", "sub", "-toolexec=/bin/ol --otherlode-wrapped", "."}},
		{"/bin/ol", []string{"-C=sub", "."}, []string{"build", "-C=sub", "-toolexec=/bin/ol --otherlode-wrapped", "."}},
		{"/my tools/ol", nil, []string{"build", `-toolexec="/my tools/ol" --otherlode-wrapped`}},
		{`C:\my tools\ol.exe`, nil, []string{"build", `-toolexec="C:\my tools\ol.exe" --otherlode-wrapped`}},
		{`/a"b/ol`, nil, []string{"build", `-toolexec=/a"b/ol --otherlode-wrapped`}},
		{`/a"b c/ol`, nil, []string{"build", `-toolexec='/a"b c/ol' --otherlode-wrapped`}},
		{"/a\rb/ol", nil, []string{"build", "-toolexec=\"/a\rb/ol\" --otherlode-wrapped"}},
	} {
		got, err := goArgs("build", c.self, c.args)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%q %q: got %q, %v", c.self, c.args, got, err)
		}
	}
	if _, err := goArgs("build", `/a"b 'c`, nil); err == nil {
		t.Error("both quotes accepted")
	}
}

func TestDevelToolchain(t *testing.T) {
	if v, ok := develToolchain("compile version devel go1.27-abc123 Mon Jan 1 buildID=x"); !ok || v != "devel" {
		t.Fatalf("devel: %q %v", v, ok)
	}
	if _, ok := develToolchain("compile version go1.26.11"); ok {
		t.Fatal("release read as devel")
	}
}

func TestNamesGoFile(t *testing.T) {
	for src, want := range map[string]bool{
		"//line /orig/total.go:1:1\npackage p\n": true,
		"//line C:\\src\\a.go:1:1\npackage p\n":  true,
		"//line /a:b/x.go:3:4\npackage p\n":      true,
		"//line total.go:1\r\npackage p\n":       true,
		"//line scan.rl:1\npackage p\n":          false,
		"//line scan.rl:1:1\npackage p\n":        false,
		"//line /a.go/scan.y:7\npackage p\n":     false,
		"package p\n":                            false,
	} {
		if got := namesGoFile([]byte(src)); got != want {
			t.Errorf("%q: got %v want %v", src, got, want)
		}
	}
}

func TestLineFile(t *testing.T) {
	for src, want := range map[string]string{
		"//line /src/a.go:1:1\npackage p\n":   "/src/a.go",
		"//line C:\\src\\a.go:1\npackage p\n": "C:\\src\\a.go",
		"package p\n":                         "",
	} {
		if got := lineFile([]byte(src)); got != want {
			t.Errorf("%q: got %q want %q", src, got, want)
		}
	}
}

func TestSplitGOFLAGS(t *testing.T) {
	for _, c := range []struct {
		in      string
		want    []string
		wantErr string
	}{
		{"", nil, ""},
		{"  \t\n ", nil, ""},
		{"-mod=mod -x", []string{"-mod=mod", "-x"}, ""},
		{"'-toolexec=otelc toolexec'", []string{"-toolexec=otelc toolexec"}, ""},
		{`"-toolexec=a b" -mod=mod`, []string{"-toolexec=a b", "-mod=mod"}, ""},
		{"-mod=mod '-toolexec=x'", []string{"-mod=mod", "-toolexec=x"}, ""},
		{"-mod=mod\t-x\n-a\r-v", []string{"-mod=mod", "-x", "-a", "-v"}, ""},
		{"-ldflags=-X 'a=b'", []string{"-ldflags=-X", "a=b"}, ""},
		{"-ldflags=-X='a b'", []string{"-ldflags=-X='a", "b'"}, ""},
		{"-x'y", []string{"-x'y"}, ""},
		{`'a"b' "c'd"`, []string{`a"b`, "c'd"}, ""},
		{"-a  -x", []string{"-a", "-x"}, ""},
		{"'' -x", []string{"", "-x"}, ""},
		{"'a'b", []string{"a", "b"}, ""},
		{"'-x", nil, "unterminated ' string"},
		{`-mod=mod "-x`, nil, `unterminated " string`},
	} {
		got, err := splitGOFLAGS(c.in)
		if c.wantErr != "" {
			if err == nil || err.Error() != c.wantErr {
				t.Errorf("%q: err %v, want %q", c.in, err, c.wantErr)
			}
			continue
		}
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, %v, want %q", c.in, got, err, c.want)
		}
	}
}

func TestOverlayFlag(t *testing.T) {
	envFile := func(t *testing.T, line string) string {
		p := filepath.Join(t.TempDir(), "env")
		if err := os.WriteFile(p, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		goflags string
		file    string
		args    []string
		want    string
	}{
		{"", "", []string{"-o", "app", "."}, ""},
		{"", "", []string{"-overlay", "o.json", "."}, "1"},
		{"", "", []string{"--overlay=o.json", "."}, "1"},
		{"", "", []string{"-overlay=o.json"}, "1"},
		{"-mod=mod -overlay=o.json", "", []string{"."}, "1"},
		{"'-overlay=my o.json'", "", []string{"."}, "1"},
		{"-overlay 'my o.json'", "", []string{"."}, "1"},
		{"", "GOFLAGS=-overlay=o.json", []string{"."}, "1"},
		{"", "GOFLAGS='-overlay=my o.json'", []string{"."}, "1"},
		{"-mod=mod", "GOFLAGS=-overlay=o.json", []string{"."}, ""},
		{"", "", []string{"-overlay", "", "."}, ""},
		{"", "", []string{"-overlay=", "."}, ""},
		{"", "", []string{"-run", "x", "-args", "-overlay", "o.json"}, "1"},
		{"", "", []string{"-asmflags", "-args", "-overlay=o.json", "."}, "1"},
		{"", "", []string{"-gcflags", "--args", "-overlay", "o.json", "."}, "1"},
		{"", "", []string{"-run", "x", "-args", "-v"}, ""},
		{"", "", []string{"-overlays=x", "."}, ""},
		{"", "", []string{"-o", "overlay", "."}, ""},
		{"", "", []string{"-tags", "overlay", "x"}, ""},
	} {
		t.Setenv("GOFLAGS", c.goflags)
		t.Setenv("GOENV", "off")
		if c.file != "" {
			t.Setenv("GOENV", envFile(t, c.file))
		}
		value, _, err := goflagsValue(nil)
		if err != nil {
			t.Fatalf("GOFLAGS %q file %q: %v", c.goflags, c.file, err)
		}
		fields, err := splitGOFLAGS(value)
		if err != nil {
			t.Fatalf("GOFLAGS %q file %q: %v", c.goflags, c.file, err)
		}
		if got := overlayFlag(fields, c.args); got != c.want {
			t.Errorf("GOFLAGS %q file %q args %q: got %q, want %q", c.goflags, c.file, c.args, got, c.want)
		}
	}
}

func TestListGOFLAGSFields(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{nil, "-json=false"},
		{[]string{"-json"}, "-json=false"},
		{[]string{"-test", "-x", "--test=true"}, "-x"},
		{[]string{"-toolexec=x"}, "-json=false"},
		{[]string{"-mod=mod", "-json", "--json", "-json=true", "-json=false", "--json=true", "-toolexec=a", "--toolexec=b", "-x"}, "-mod=mod -x"},
		{[]string{"-jsonx", "-mod=mod"}, "-jsonx -mod=mod"},
		{[]string{"-ldflags=-X a=b"}, "'-ldflags=-X a=b'"},
		{[]string{"-ldflags=-X a=\"b\""}, "'-ldflags=-X a=\"b\"'"},
		{[]string{"-ldflags=-X a='b' c"}, "\"-ldflags=-X a='b' c\""},
		{[]string{"'x", "\"y"}, "\"'x\" '\"y'"},
		{[]string{"-ldflags=a'b", "-p=2"}, "-ldflags=a'b -p=2"},
		{[]string{"tab\there"}, "'tab\there'"},
		{[]string{""}, "''"},
	} {
		got, err := listGOFLAGS(c.in)
		if err != nil || got != c.want {
			t.Errorf("%q: got %q, %v, want %q", c.in, got, err, c.want)
			continue
		}
		back, err := splitGOFLAGS(got)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		for _, f := range back {
			if f == "-json=false" {
				continue
			}
			if !slices.Contains(c.in, f) {
				t.Errorf("%q: split %q gave %q", c.in, got, f)
			}
		}
	}
}

func TestListGOFLAGSRefusesAFieldItCannotQuote(t *testing.T) {
	for _, in := range [][]string{{"-a b'c\"d", "-x"}, {"'a\"b c"}} {
		if got, err := listGOFLAGS(in); err == nil {
			t.Errorf("%q: got %q, want an error", in, got)
		}
	}
}

func TestNoRulesMessageNamesTheModuleWithJSONInGOFLAGS(t *testing.T) {
	t.Chdir(fixture(t, "basic"))
	t.Setenv("GOFLAGS", "-json")
	if msg := noRulesMessage(); !strings.HasSuffix(msg, "="+"example.com/basic") {
		t.Errorf("got %q", msg)
	}
}
