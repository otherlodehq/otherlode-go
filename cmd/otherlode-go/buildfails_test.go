package main

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func releaseRuntime(t *testing.T, dir, version string) []string {
	t.Helper()
	proxy := t.TempDir()
	at := filepath.Join(proxy, filepath.FromSlash(modulePath), "@v")
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(at, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gomod, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	write("list", version+"\n")
	write(version+".info", `{"Version":"`+version+`"}`)
	write(version+".mod", string(gomod))
	f, err := os.Create(filepath.Join(at, version+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := zip.NewWriter(f)
	add := func(name string, body []byte) {
		w, err := z.Create(modulePath + "@" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(body)
	}
	add("go.mod", gomod)
	for _, root := range []string{"otherlode", "internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(repoRoot, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "testdata") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(repoRoot, path)
			add(filepath.ToSlash(rel), b)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/basic\n\ngo 1.26\n\nrequire "+modulePath+" "+version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{"GOPROXY=file://" + filepath.ToSlash(proxy), "GOSUMDB=off", "GOMODCACHE=" + t.TempDir(), "GOFLAGS=-mod=mod -modcacherw"}
}

func TestTheBuildSaysWhyItFails(t *testing.T) {
	const rule = "OTHERLODE_INCLUDE_PACKAGES=example.com/basic"
	for name, c := range map[string]struct {
		env  func(*testing.T, string) []string
		args []string
		want string
	}{
		"a runtime of another version": {
			func(t *testing.T, dir string) []string { return append(releaseRuntime(t, dir, "v0.9.9"), rule) },
			[]string{"."},
			"otherlode-go is a development build but example.com/basic requires go.otherlode.dev/go v0.9.9; run the tool as a tool dependency of the application (go tool otherlode-go), or align the two versions",
		},
		"a rule that names the standard library": {
			func(*testing.T, string) []string { return []string{rule + ",fmt"} },
			[]string{"."},
			"the include rules (example.com/basic,fmt) match the standard library package fmt, which is never woven; name only your own packages",
		},
		".go files that do not import the runtime": {
			func(t *testing.T, dir string) []string {
				if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return []string{rule}
			},
			[]string{"main.go"},
			"otherlode-go builds packages, not lists of .go files; name the main package by its import path or directory",
		},
		".go files in place of a package": {
			func(*testing.T, string) []string { return []string{rule} },
			[]string{"main.go"},
			"otherlode-go builds packages, not lists of .go files; name the main package by its import path or directory",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fixture(t, "basic")
			out, err := runIn(dir, goEnv(c.env(t, dir)...), toolBin, append([]string{"build", "-o", "app"}, c.args...)...)
			if err == nil || !strings.Contains(out, c.want) {
				t.Fatalf("err %v, want %q\n%s", err, c.want, out)
			}
		})
	}
	t.Run("a development toolchain", func(t *testing.T) {
		compile := filepath.Join(t.TempDir(), "compile")
		if err := os.WriteFile(compile, []byte("#!/bin/sh\necho 'compile version devel go1.27-abc123 Mon Jan 1 buildID=x'\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		out, err := runIn(".", goEnv(rule), toolBin, compile, "-V=full")
		want := "devel is a development Go toolchain, which otherlode-go does not support; use a Go release"
		if err == nil || !strings.Contains(out, want) {
			t.Fatalf("err %v, want %q\n%s", err, want, out)
		}
	})
}
