package chiweave

import (
	"fmt"
	"go/build"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func chiVersions() []string {
	var out []string
	last := map[int]int{0: 14, 1: 0, 2: 5, 3: 2, 4: 0, 5: 0}
	for minor := 0; minor <= 5; minor++ {
		for patch := 0; patch <= last[minor]; patch++ {
			out = append(out, fmt.Sprintf("v5.%d.%d", minor, patch))
		}
	}
	return out
}

func chiDir(t *testing.T, version string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	mod, rel := Path, filepath.Join("chi", "v5@"+version)
	if !strings.HasPrefix(version, "v5.") {
		mod, rel = Path1, "chi@"+version
	}
	dir := filepath.Join(strings.TrimSpace(string(out)), "github.com", "go-chi", rel)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("chi %s is not in the module cache; run: GOPROXY=https://proxy.golang.org go mod download %s@%s", version, mod, version)
	}
	return dir
}

func releaseFiles(t *testing.T, version string) (dir string, names []string) {
	t.Helper()
	src := chiDir(t, version)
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

func pathOf(version string) string {
	if strings.HasPrefix(version, "v5.") {
		return Path
	}
	return Path1
}

func inputOf(t *testing.T, version, dir string, names []string, race bool) Input {
	t.Helper()
	in := input(t, dir, names, race)
	if p := pathOf(version); p != Path {
		in.Args[1], in.Path = p, p
	}
	return in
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
