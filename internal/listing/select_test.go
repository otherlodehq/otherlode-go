package listing

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func ctxtFor(goos, goarch string, cgo bool, tags ...string) *build.Context {
	c := build.Default
	c.GOOS, c.GOARCH, c.CgoEnabled, c.BuildTags = goos, goarch, cgo, tags
	return &c
}

func names(dir string, paths []string) []string {
	var out []string
	for _, p := range paths {
		rel, _ := filepath.Rel(dir, p)
		out = append(out, rel)
	}
	return out
}

func TestSelectFiles(t *testing.T) {
	dir := writeDir(t, map[string]string{
		"b.go":          "package p\n",
		"a.go":          "package p\n",
		"a_test.go":     "package p\n",
		"x_test.go":     "package p_test\n",
		"on_linux.go":   "package p\n",
		"on_windows.go": "package p\n",
		"on_arm64.go":   "package p\n",
		"tagged.go":     "//go:build custom\n\npackage p\n",
		"untagged.go":   "//go:build !custom\n\npackage p\n",
		"skip.go":       "//go:build ignore\n\npackage p\n",
		"_hidden.go":    "package p\n",
		"c.go":          "package p\n\n// #include <stdio.h>\nimport \"C\"\n",
		"data.txt":      "not go",
	})
	got, name, err := SelectFiles(ctxtFor("linux", "amd64", false), dir)
	if err != nil || name != "p" {
		t.Fatal(name, err)
	}
	if want := []string{"a.go", "b.go", "on_linux.go", "untagged.go"}; !slices.Equal(names(dir, got), want) {
		t.Fatalf("%v, want %v", names(dir, got), want)
	}
	got, _, err = SelectFiles(ctxtFor("windows", "arm64", true, "custom"), dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.go", "b.go", "c.go", "on_arm64.go", "on_windows.go", "tagged.go"}; !slices.Equal(names(dir, got), want) {
		t.Fatalf("%v, want %v", names(dir, got), want)
	}
}

func TestSelectFilesMismatchedClauses(t *testing.T) {
	dir := writeDir(t, map[string]string{"a.go": "package p\n", "b.go": "package q\n"})
	if _, _, err := SelectFiles(ctxtFor("linux", "amd64", false), dir); err == nil {
		t.Fatal("no error")
	}
}

func TestSelectFilesNone(t *testing.T) {
	dir := writeDir(t, map[string]string{"a_test.go": "package p\n", "c.go": "package p\n\nimport \"C\"\n"})
	got, name, err := SelectFiles(ctxtFor("linux", "amd64", false), dir)
	if err != nil || len(got) != 0 || name != "" {
		t.Fatal(got, name, err)
	}
}
