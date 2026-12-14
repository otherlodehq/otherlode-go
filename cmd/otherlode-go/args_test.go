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
	if parseCompile([]string{"-trimpath", "/w/b001=>", "-p", "a"}).trimpath {
		t.Error("a build without -trimpath reads as one with it")
	}
	if !parseCompile([]string{"-trimpath", "/w/b001=>;/src/a=>example.com/a", "-p", "a"}).trimpath {
		t.Error("a -trimpath build reads as one without it")
	}
}
