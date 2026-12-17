package grpcweave

import (
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var grpcReleases = []string{"v1.63.0", "v1.69.4", "v1.77.0", "v1.79.3", "v1.83.2", "v1.86.0"}

func grpcDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "google.golang.org", "grpc@"+version)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("grpc-go %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download google.golang.org/grpc@%s", version, version)
	}
	return dir
}

func copyRoot(t *testing.T, src string) (dir string, names []string) {
	t.Helper()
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

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	return copyRoot(t, grpcDir(t, version))
}

func rootSources(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("OTHERLODE_GRPC_ROOTSRC")
	if dir == "" {
		t.Skip("set OTHERLODE_GRPC_ROOTSRC to a directory of <version>/ root-package sources")
	}
	return dir
}

func rootVersions(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(rootSources(t))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return versionLess(out[i], out[j]) })
	return out
}

func versionLess(a, b string) bool {
	pa, pb := strings.Split(a[1:], "."), strings.Split(b[1:], ".")
	for i := range pa {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return false
}

func rootFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	return copyRoot(t, filepath.Join(rootSources(t), version))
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
