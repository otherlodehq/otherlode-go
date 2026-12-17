package muxweave

import (
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func muxVersions() []string {
	return []string{"v1.7.0", "v1.7.1", "v1.7.2", "v1.7.3", "v1.7.4", "v1.8.0", "v1.8.1"}
}

func muxDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "gorilla", "mux@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("gorilla/mux %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/gorilla/mux@%s", version, version)
	}
	return dir
}

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	src := muxDir(t, version)
	pkg, err := build.ImportDir(src, 0)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	for _, f := range pkg.GoFiles {
		b, err := os.ReadFile(filepath.Join(src, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
			t.Fatal(err)
		}
		names = append(names, f)
	}
	return dir, names
}

func input(t *testing.T, dir string, names []string, race bool) Input {
	t.Helper()
	args := []string{"-p", Path}
	var files []int
	for _, n := range names {
		files = append(files, len(args))
		args = append(args, filepath.Join(dir, n))
	}
	return Input{Args: args, Files: files, Race: race, Dir: t.TempDir(), Imports: func(string) bool { return true }}
}
