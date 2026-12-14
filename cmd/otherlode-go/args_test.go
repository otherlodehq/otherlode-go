package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestResponseFileRoundTrip(t *testing.T) {
	args := []string{"-p", "x", "a\\b", "line\nbreak", "/src/f.go"}
	dir := t.TempDir()
	out, err := writeArgs(dir, args, true)
	if err != nil {
		t.Fatal(err)
	}
	got, resp, err := expandArgs(out)
	if err != nil || !resp || !slices.Equal(got, args) {
		t.Fatalf("got %q resp %v err %v", got, resp, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "args.rsp"))
	if string(b) != "-p\nx\na\\\\b\nline\\nbreak\n/src/f.go\n" {
		t.Fatalf("file %q", b)
	}
}

func TestParseCompile(t *testing.T) {
	c := parseCompile([]string{"-o", "/w/b001/_pkg_.a", "-trimpath", "/w=>", "-p", "example.com/a", "-lang=go1.26", "-race", "-importcfg", "/w/importcfg", "-pack", "/src/a.go", "/src/b.go"})
	if c.pkg != "example.com/a" || c.out != "/w/b001/_pkg_.a" || c.lang != "go1.26" || !c.race || c.std || c.importcfg != "/w/importcfg" || !slices.Equal(c.files, []int{11, 12}) {
		t.Fatalf("%+v", c)
	}
}

func TestParseCompileSeesATrimpathBuild(t *testing.T) {
	for _, c := range []struct {
		name, value string
		want        bool
	}{
		{"no flag", "/w/b001=>", false},
		{"trimpath", "/src/a=>example.com/a;/w/b001=>", true},
		{"trimpath of a module", "/mod/x@v1/sub=>x@v1/sub;/w/b001=>", true},
		{"overlay without trimpath", "/tmp/overlay/main.go=>/src/a/main.go;/w/b001=>", false},
		{"overlay with trimpath", "/src/a=>example.com/a;/tmp/overlay/main.go=>example.com/a/main.go;/w/b001=>", true},
	} {
		if got := parseCompile([]string{"-trimpath", c.value, "-p", "a"}).trimpath; got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
