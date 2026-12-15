package main

import (
	"slices"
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

func TestOverlayFlag(t *testing.T) {
	for _, c := range []struct {
		goflags string
		args    []string
		want    string
	}{
		{"", []string{"-o", "app", "."}, ""},
		{"", []string{"-overlay", "o.json", "."}, "1"},
		{"", []string{"--overlay=o.json", "."}, "1"},
		{"", []string{"-overlay=o.json"}, "1"},
		{"-mod=mod -overlay=o.json", []string{"."}, "1"},
		{"", []string{"-overlay", "", "."}, ""},
		{"", []string{"-overlay=", "."}, ""},
		{"", []string{"-run", "x", "-args", "-overlay", "o.json"}, ""},
		{"", []string{"-overlays=x", "."}, ""},
		{"", []string{"-o", "overlay", "."}, ""},
		{"", []string{"-tags", "overlay", "x"}, ""},
	} {
		t.Setenv("GOFLAGS", c.goflags)
		if got := overlayFlag(c.args); got != c.want {
			t.Errorf("GOFLAGS %q args %q: got %q, want %q", c.goflags, c.args, got, c.want)
		}
	}
}
