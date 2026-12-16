package echo5weave

import (
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func echoVersions(t *testing.T) []string {
	t.Helper()
	var out []string
	last := map[int]int{0: 4, 1: 1, 2: 1, 3: 1, 4: 7, 5: 0}
	for minor := 0; minor <= 5; minor++ {
		for patch := 0; patch <= last[minor]; patch++ {
			out = append(out, fmt.Sprintf("v5.%d.%d", minor, patch))
		}
	}
	return out
}

func echoDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "labstack", "echo", "v5@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("echo %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download github.com/labstack/echo/v5@%s", version, version)
	}
	return dir
}

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	src := echoDir(t, version)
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
