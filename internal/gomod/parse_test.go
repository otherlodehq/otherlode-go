package gomod

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var parseFixtures = []struct {
	name string
	data string
	want outcome
}{
	{"minimal", "module example.com/a\n", bothAccept},
	{"no trailing newline", "module example.com/a", bothAccept},
	{"empty", "", stricter},
	{"comments only", "// hi\n", stricter},
	{"go and toolchain", "module example.com/a\ngo 1.21.3\ntoolchain go1.22.1\n", bothAccept},
	{"toolchain default", "module example.com/a\ntoolchain default\n", bothAccept},
	{"toolchain bad", "module example.com/a\ntoolchain 1.22\n", bothReject},
	{"go rc", "module example.com/a\ngo 1.21rc1\n", bothAccept},
	{"go bad", "module example.com/a\ngo 1\n", bothReject},
	{"go bad v prefix", "module example.com/a\ngo v1.21\n", bothReject},
	{"go quoted", "module example.com/a\ngo \"1.21\"\n", bothReject},
	{"go twice", "module example.com/a\ngo 1.21\ngo 1.22\n", bothReject},
	{"go two args", "module example.com/a\ngo 1.21 1.22\n", bothReject},
	{"go block", "module example.com/a\ngo (\n1.21\n)\n", bothReject},
	{"module quoted", "module \"example.com/a\"\n", bothAccept},
	{"module raw quoted", "module `example.com/a`\n", bothReject},
	{"module block", "module (\nexample.com/a\n)\n", bothAccept},
	{"module block two", "module (\nexample.com/a\nexample.com/b\n)\n", bothReject},
	{"module twice", "module example.com/a\nmodule example.com/b\n", bothReject},
	{"module two args", "module example.com/a example.com/b\n", bothReject},
	{"module none", "go 1.21\n", stricter},
	{"module reserved", "module go\n", stricter},
	{"module deprecated", "// Deprecated: use example.com/b\nmodule example.com/a\n", bothAccept},
	{"module deprecated block", "// Deprecated: gone\nmodule (\nexample.com/a\n)\n", bothAccept},
	{"module deprecated suffix", "module example.com/a // Deprecated: no\n", bothAccept},
	{"module single quote", "module 'example.com/a'\n", bothReject},
	{"module escape", "module \"example.com/\\u0061\"\n", bothAccept},
	{"module bad escape", "module \"example.com/\\q\"\n", bothReject},
	{"unterminated string", "module \"example.com/a\n", bothReject},
	{"unterminated string eof", "module \"example.com/a", bothReject},
	{"block comment", "module example.com/a\n/* x */\n", bothReject},
	{"block comment inline", "module example.com/a /* x */\n", bothReject},
	{"slash inside ident", "module example.com/a/*b\n", bothReject},
	{"comment inside ident", "module example.com/a//b\n", bothAccept},
	{"CRLF", "module example.com/a\r\n\r\ngo 1.21\r\nrequire (\r\n\texample.com/b v1.0.0 // indirect\r\n)\r\n", bothAccept},
	{"CRLF comment indirect", "module example.com/a\r\nrequire example.com/b v1.0.0 // indirect\r\n", bothAccept},
	{"tabs", "module\texample.com/a\n\trequire\texample.com/b\tv1.0.0\n", bothAccept},
	{"require line", "module example.com/a\nrequire example.com/b v1.2.3\n", bothAccept},
	{"require indirect", "module example.com/a\nrequire example.com/b v1.2.3 // indirect\n", bothAccept},
	{"require indirect semicolon", "module example.com/a\nrequire example.com/b v1.2.3 // indirect; for x\n", bothAccept},
	{"require indirect text", "module example.com/a\nrequire example.com/b v1.2.3 // not indirect\n", bothAccept},
	{"require indirect extra", "module example.com/a\nrequire example.com/b v1.2.3 // indirect extra\n", bothAccept},
	{"require indirect no space", "module example.com/a\nrequire example.com/b v1.2.3 //indirect\n", bothAccept},
	{"require indirect before", "module example.com/a\n// indirect\nrequire example.com/b v1.2.3\n", bothAccept},
	{"require block", "module example.com/a\nrequire (\n\texample.com/b v1.2.3\n\texample.com/c v1.0.0 // indirect\n)\n", bothAccept},
	{"require block comments", "module example.com/a\nrequire ( // c\n\t// c\n\n\texample.com/b v1.2.3 // indirect\n\t// c\n) // c\n", bothAccept},
	{"require empty block", "module example.com/a\nrequire ()\n", bothAccept},
	{"require empty block spaced", "module example.com/a\nrequire (\n)\n", bothAccept},
	{"require paren inline", "module example.com/a\nrequire ( example.com/b v1.0.0 )\n", bothReject},
	{"require paren inline empty", "module example.com/a\nrequire ( ) x\n", bothReject},
	{"require unterminated block", "module example.com/a\nrequire (\n\texample.com/b v1.0.0\n", bothReject},
	{"require close junk", "module example.com/a\nrequire (\n)x\n", bothReject},
	{"require close junk space", "module example.com/a\nrequire (\n) x\n", bothReject},
	{"require quoted", "module example.com/a\nrequire \"example.com/b\" \"v1.0.0\"\n", bothAccept},
	{"require raw", "module example.com/a\nrequire `example.com/b` v1.0.0\n", bothReject},
	{"require raw version", "module example.com/a\nrequire example.com/b `v1.0.0`\n", bothReject},
	{"require one arg", "module example.com/a\nrequire example.com/b\n", bothReject},
	{"require three args", "module example.com/a\nrequire example.com/b v1.0.0 v1.1.0\n", bothReject},
	{"require short version", "module example.com/a\nrequire example.com/b v1.2\n", stricter},
	{"require build version", "module example.com/a\nrequire example.com/b v1.2.3+meta\n", stricter},
	{"require incompatible", "module example.com/a\nrequire example.com/b v2.0.0+incompatible\n", bothAccept},
	{"require v2 no suffix", "module example.com/a\nrequire example.com/b v2.0.0\n", bothReject},
	{"require v2 path", "module example.com/a\nrequire example.com/b/v2 v2.0.0\n", bothAccept},
	{"require v2 path v1", "module example.com/a\nrequire example.com/b/v2 v1.0.0\n", bothReject},
	{"require v1 path", "module example.com/a\nrequire example.com/b/v1 v1.0.0\n", bothReject},
	{"require gopkg", "module example.com/a\nrequire gopkg.in/yaml.v2 v2.4.0\nrequire gopkg.in/check.v1 v0.0.0-20161208181325-20d25e280405\n", bothAccept},
	{"require gopkg bad", "module example.com/a\nrequire gopkg.in/yaml v2.4.0\n", bothReject},
	{"require prerelease", "module example.com/a\nrequire example.com/b v1.0.0-rc.1\n", bothAccept},
	{"require pseudo", "module example.com/a\nrequire example.com/b v0.0.0-20200101000000-abcdefabcdef\n", bothAccept},
	{"require leading zero", "module example.com/a\nrequire example.com/b v01.0.0\n", bothReject},
	{"require unicode path", "module example.com/a\nrequire example.com/é v1.0.0\n", bothAccept},
	{"require twice", "module example.com/a\nrequire example.com/b v1.0.0\nrequire example.com/b v1.1.0\n", bothAccept},
	{"require quote in token", "module example.com/a\nrequire example.com/b\"c v1.0.0\n", bothReject},
	{"require bracket token", "module example.com/a\nrequire example.com/b[c v1.0.0\n", bothReject},
	{"require comma token", "module example.com/a\nrequire example.com/b,c v1.0.0\n", bothReject},
	{"require brace", "module example.com/a\nrequire example.com/b {x} v1.0.0\n", bothReject},
	{"require nul", "module example.com/a\nrequire example.com/b\x00 v1.0.0\n", bothReject},
	{"unknown directive", "module example.com/a\nfoo bar\n", bothReject},
	{"unknown block", "module example.com/a\nfoo (\nbar\n)\n", bothReject},
	{"block with extra token", "module example.com/a\nrequire foo (\nexample.com/b v1.0.0\n)\n", bothReject},
	{"lone paren", "module example.com/a\n)\n", bothReject},
	{"lone open paren", "module example.com/a\n(\n", bothReject},
	{"verb in block", "module example.com/a\nrequire (\nrequire example.com/b v1.0.0\n)\n", bothReject},
	{"exclude", "module example.com/a\nexclude example.com/b v1.0.0\nexclude (\n example.com/c v1.0.0\n example.com/b v1.0.0\n)\n", bothAccept},
	{"exclude bad version", "module example.com/a\nexclude example.com/b latest\n", bothReject},
	{"godebug", "module example.com/a\ngodebug default=go1.21\ngodebug (\n a=b\n c=d=e\n)\n", bothAccept},
	{"godebug bad", "module example.com/a\ngodebug a\n", bothReject},
	{"godebug quote", "module example.com/a\ngodebug \"a=b\"\n", bothReject},
	{"godebug comma", "module example.com/a\ngodebug a=b,c=d\n", bothReject},
	{"godebug two", "module example.com/a\ngodebug a=b c=d\n", bothReject},
	{"tool", "module example.com/a\ntool example.com/t\ntool (\n example.com/u\n example.com/t\n)\n", bothAccept},
	{"tool two", "module example.com/a\ntool a b\n", bothReject},
	{"ignore", "module example.com/a\nignore ./foo\nignore (\n \"bar baz\"\n ./foo\n)\n", bothAccept},
	{"ignore none", "module example.com/a\nignore\n", bothReject},
	{"replace dir", "module example.com/a\nreplace example.com/b => ../b\n", bothAccept},
	{"replace dot", "module example.com/a\nreplace example.com/b => .\n", bothAccept},
	{"replace dotdot", "module example.com/a\nreplace example.com/b => ..\n", bothAccept},
	{"replace abs", "module example.com/a\nreplace example.com/b => /tmp/b\n", bothAccept},
	{"replace windows drive", "module example.com/a\nreplace example.com/b => C:/b\n", bothAccept},
	{"replace backslash", "module example.com/a\nreplace example.com/b => ..\\b\n", bothReject},
	{"replace dir with version", "module example.com/a\nreplace example.com/b => ../b v1.0.0\n", bothReject},
	{"replace module", "module example.com/a\nreplace example.com/b => example.com/c v1.0.0\n", bothAccept},
	{"replace module no version", "module example.com/a\nreplace example.com/b => example.com/c\n", bothReject},
	{"replace at version", "module example.com/a\nreplace example.com/b => example.com/c@v1.0.0\n", bothReject},
	{"replace old version", "module example.com/a\nreplace example.com/b v1.0.0 => example.com/c v1.2.0\n", bothAccept},
	{"replace old version dir", "module example.com/a\nreplace example.com/b v1.0.0 => ./b\n", bothAccept},
	{"replace old bad version", "module example.com/a\nreplace example.com/b v1 => ./b\n", stricter},
	{"replace old v2", "module example.com/a\nreplace example.com/b/v2 v2.0.0 => ./b\n", bothAccept},
	{"replace old v2 mismatch", "module example.com/a\nreplace example.com/b/v2 v1.0.0 => ./b\n", bothReject},
	{"replace new major mismatch", "module example.com/a\nreplace example.com/b => example.com/c/v2 v1.0.0\n", stricter},
	{"replace new major match", "module example.com/a\nreplace example.com/b => example.com/c/v2 v2.0.0\n", bothAccept},
	{"replace new malformed path", "module example.com/a\nreplace example.com/b => example.com/c/v1 v1.0.0\n", stricter},
	{"require bad utf8", "module example.com/a\nrequire example.com/b\xff v1.0.0\n", stricter},
	{"module path not import path", "module example.com/a b\n", bothReject},
	{"module path with plus", "module example.com/a+b\n", bothAccept},
	{"module path with colon", "module example.com/a:b\n", stricter},
	{"module path empty", "module \"\"\n", stricter},
	{"require gopkgin", "module example.com/a\nrequire gopkg.in/yaml.v2 v2.0.0-20180101000000-gopkgin-v2.4.0\n", stricter},
	{"replace no arrow", "module example.com/a\nreplace example.com/b ../b\n", bothReject},
	{"replace arrow missing target", "module example.com/a\nreplace example.com/b =>\n", bothReject},
	{"replace too many", "module example.com/a\nreplace example.com/b v1.0.0 => example.com/c v1.0.0 x\n", bothReject},
	{"replace arrow quoted", "module example.com/a\nreplace example.com/b \"=>\" ../b\n", bothReject},
	{"replace quoted", "module example.com/a\nreplace \"example.com/b\" => \"../b\"\n", bothAccept},
	{"replace block", "module example.com/a\nreplace (\n example.com/b => ../b\n example.com/c v1.0.0 => example.com/d v1.0.0\n)\n", bothAccept},
	{"replace duplicate same", "module example.com/a\nreplace example.com/b => ../b\nreplace example.com/b => ../b\n", bothAccept},
	{"replace duplicate differing", "module example.com/a\nreplace example.com/b => ../b\nreplace example.com/b => ../c\n", stricter},
	{"replace wildcard and versioned", "module example.com/a\nreplace example.com/b => ../b\nreplace example.com/b v1.0.0 => ../c\n", bothAccept},
	{"replace unicode dir", "module example.com/a\nreplace example.com/b => ./é\n", bothAccept},
	{"replace space dir", "module example.com/a\nreplace example.com/b => \"./a b\"\n", bothAccept},
	{"retract single", "module example.com/a\nretract v1.0.0\n", bothAccept},
	{"retract interval", "module example.com/a\nretract [v1.0.0, v1.1.0]\n", bothAccept},
	{"retract interval tight", "module example.com/a\nretract [v1.0.0,v1.1.0]\n", bothAccept},
	{"retract block", "module example.com/a\nretract (\n v1.0.0 // a\n [v1.1.0, v1.2.0]\n)\n", bothAccept},
	{"retract rationale", "module example.com/a\n// why\nretract v1.0.0\n", bothAccept},
	{"retract open interval", "module example.com/a\nretract (v1.0.0, v1.1.0)\n", bothReject},
	{"retract open paren", "module example.com/a\nretract (v1.0.0, v1.1.0]\n", bothReject},
	{"retract unterminated", "module example.com/a\nretract [v1.0.0, v1.1.0\n", bothReject},
	{"retract no comma", "module example.com/a\nretract [v1.0.0 v1.1.0]\n", bothReject},
	{"retract trailing", "module example.com/a\nretract v1.0.0 v1.1.0\n", bothReject},
	{"retract none", "module example.com/a\nretract\n", bothReject},
	{"retract short version", "module example.com/a\nretract v1.0\n", stricter},
	{"retract wrong major", "module example.com/a/v2\nretract v1.0.0\n", stricter},
	{"retract before module", "retract v1.0.0\nmodule example.com/a\n", bothAccept},
	{"retract without module", "retract v1.0.0\n", stricter},
	{"everything", "// c\nmodule example.com/a\n\ngo 1.22\n\ntoolchain go1.22.1\n\ngodebug x=y\n\nrequire (\n\texample.com/b v1.0.0\n\texample.com/c v2.0.0+incompatible // indirect\n)\n\nreplace example.com/b => ./b\n\nexclude example.com/c v2.0.1+incompatible\n\nretract v1.0.0\n\ntool example.com/b/cmd\n\nignore ./x\n", bothAccept},
}

func TestParseFixturesAgainstGoCommand(t *testing.T) {
	o := newOracle(t)
	for _, tc := range parseFixtures {
		t.Run(tc.name, func(t *testing.T) {
			o.t = t
			if got := o.compare(tc.name, []byte(tc.data)); got != tc.want {
				t.Errorf("outcome %d, want %d", got, tc.want)
			}
		})
	}
}

func TestParseReadsDirectives(t *testing.T) {
	data := "module example.com/a\ngo 1.21.3\ntoolchain go1.22.1\n" +
		"require (\n\texample.com/b v1.2.3 // indirect\n\t\"example.com/c\" v0.0.0-20200101000000-abcdefabcdef\n)\n" +
		"replace example.com/b => ../b\n" +
		"replace example.com/c v0.0.0-20200101000000-abcdefabcdef => example.com/d v1.0.0\n" +
		"exclude example.com/z v1.0.0\n" +
		"retract [v1.0.0, v1.1.0]\nretract v1.2.0\n" +
		"ignore ./foo\ntool example.com/t\ngodebug a=b\n"
	f, err := Parse([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	want := &File{
		Module: "example.com/a", Go: "1.21.3", Toolchain: "go1.22.1",
		Godebug: []Godebug{{"a", "b"}},
		Require: []Require{
			{"example.com/b", "v1.2.3", true},
			{"example.com/c", "v0.0.0-20200101000000-abcdefabcdef", false},
		},
		Replace: []Replace{
			{"example.com/b", "", "../b", ""},
			{"example.com/c", "v0.0.0-20200101000000-abcdefabcdef", "example.com/d", "v1.0.0"},
		},
		Exclude: []Exclude{{"example.com/z", "v1.0.0"}},
		Retract: []Retract{{"v1.0.0", "v1.1.0"}, {"v1.2.0", "v1.2.0"}},
		Tool:    []string{"example.com/t"},
		Ignore:  []string{"./foo"},
	}
	if !reflectEqual(f, want) {
		t.Errorf("got  %+v\nwant %+v", f, want)
	}
}

func TestParseErrorNamesLine(t *testing.T) {
	_, err := Parse([]byte("module example.com/a\n\nfoo bar\n"))
	if err == nil || !strings.Contains(err.Error(), "go.mod:3:") {
		t.Errorf("err = %v, want line 3", err)
	}
}

func corpusRoots(t *testing.T) []string {
	var roots []string
	if out, err := goEnv("GOMODCACHE"); err == nil && out != "" {
		roots = append(roots, out)
	}
	for _, r := range filepath.SplitList(os.Getenv("OTHERLODE_GOMOD_CORPUS")) {
		if r != "" {
			roots = append(roots, r)
		}
	}
	return roots
}

func TestParseCorpusAgainstGoCommand(t *testing.T) {
	o := newOracle(t)
	counts := map[outcome]int{}
	seen := map[string]bool{}
	for _, root := range corpusRoots(t) {
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || seen[path] {
				return nil
			}
			name := d.Name()
			if name != "go.mod" && !(strings.HasSuffix(name, ".mod") && strings.Contains(path, string(filepath.Separator)+"download"+string(filepath.Separator))) {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			seen[path] = true
			got := o.compare(path, data)
			if got == stricter {
				_, err := Parse(data)
				t.Errorf("%s: go command accepts, Parse refuses: %v", path, err)
			}
			counts[got]++
			return nil
		})
	}
	t.Logf("compared %d files: both accept %d, both reject %d, Parse stricter %d", len(seen), counts[bothAccept], counts[bothReject], counts[stricter])
	if len(seen) == 0 {
		t.Skip("no go.mod files found")
	}
	if counts[stricter] > 0 {
		t.Errorf("Parse refuses %d real go.mod files the go command accepts", counts[stricter])
	}
}

func TestParseMutationsAgainstGoCommand(t *testing.T) {
	o := newOracle(t)
	var seeds [][]byte
	for _, tc := range parseFixtures {
		seeds = append(seeds, []byte(tc.data))
	}
	for _, root := range corpusRoots(t) {
		n := 0
		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() != "go.mod" || n >= 15 {
				return nil
			}
			if data, err := os.ReadFile(path); err == nil && len(data) < 4000 {
				seeds = append(seeds, data)
				n++
			}
			return nil
		})
	}
	seed64, _ := strconv.ParseInt(os.Getenv("OTHERLODE_GOMOD_SEED"), 10, 64)
	rounds, _ := strconv.Atoi(os.Getenv("OTHERLODE_GOMOD_ROUNDS"))
	if rounds == 0 {
		rounds = 8
	}
	rng := rand.New(rand.NewSource(seed64 + 1))
	const inserts = "\"`()[],/ \n\t=>\r\\;'{}\x00é"
	runs := 0
	for _, seed := range seeds {
		for i := 0; i < rounds && len(seed) > 0; i++ {
			data := append([]byte(nil), seed...)
			pos := rng.Intn(len(data))
			switch rng.Intn(4) {
			case 0:
				data = data[:pos]
			case 1:
				data = append(data[:pos], data[pos+1:]...)
			case 2:
				r := []rune(inserts)
				ins := string(r[rng.Intn(len(r))])
				data = append(data[:pos], append([]byte(ins), data[pos:]...)...)
			case 3:
				lines := bytes.SplitAfter(data, []byte("\n"))
				k := rng.Intn(len(lines))
				lines = append(lines[:k+1], lines[k:]...)
				data = bytes.Join(lines, nil)
			}
			o.compare("mutation "+strconv.Quote(string(data)), data)
			runs++
		}
	}
	t.Logf("compared %d mutated files", runs)
}
