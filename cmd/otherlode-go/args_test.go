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

func TestParseCompileSeesAssemblyByItsSymabisFlag(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
		want bool
		n    int
	}{
		{"no assembly", []string{"-p", "a", "-complete", "/src/a.go"}, false, 1},
		{"symabis with its file", []string{"-p", "a", "-symabis", "/w/b001/symabis", "-asmhdr", "/w/b001/go_asm.h", "/src/a.go"}, true, 1},
		{"symabis with an equals sign", []string{"-p", "a", "-symabis=/w/b001/symabis", "/src/a.go"}, true, 1},
		{"a file that ends in .go after the flag", []string{"-p", "a", "-symabis", "/w/b001/x.go", "/src/a.go"}, true, 1},
	} {
		got := parseCompile(c.args)
		if got.symabis != c.want || len(got.files) != c.n {
			t.Errorf("%s: symabis %v with %d files, want %v with %d: %+v", c.name, got.symabis, len(got.files), c.want, c.n, got)
		}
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

func TestAMainIsTheTestMainByItsGeneratedFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		args    []string
		variant bool
		want    bool
	}{
		{"generated test main", []string{"-p", "main", "/tmp/b001/_testmain.go"}, false, true},
		{"test main under -cover", []string{"-p", "main", "/tmp/b001/covervars.go", "/tmp/b001/_testmain.cover.go"}, false, true},
		{"test main among other files", []string{"-p", "main", "a.go", "/tmp/b001/_testmain.go"}, false, true},
		{"a main whose path ends in .test", []string{"-p", "main", "main.go"}, false, false},
		{"a package that is not main", []string{"-p", "example.com/x", "/tmp/b001/_testmain.go"}, false, false},
		{"a test variant", []string{"-p", "main", "/tmp/b001/_testmain.go"}, true, false},
		{"a file of another name", []string{"-p", "main", "/tmp/b001/testmain.go"}, false, false},
	} {
		if got := isTestMain(parseCompile(tc.args), tc.args, tc.variant); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
