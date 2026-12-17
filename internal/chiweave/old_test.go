package chiweave

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var chiV1Read = []string{"v1.5.2", "v1.5.3", "v1.5.4", "v1.5.5"}

func chiUnread(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(strings.TrimSpace(string(out)), "github.com", "go-chi"))
	if err != nil {
		t.Fatal(err)
	}
	unread := []string{"v1.5.0", "v1.5.1"}
	for _, e := range entries {
		if v, ok := strings.CutPrefix(e.Name(), "chi@"); ok && strings.HasSuffix(v, "+incompatible") {
			unread = append(unread, v)
		}
	}
	return unread
}

func TestEveryReadChiV1ReleaseMatchesTheV5_0_0Set(t *testing.T) {
	for _, v := range chiV1Read {
		dir, names := releaseFiles(t, v)
		reason, set, _, err := plan(inputOf(t, v, dir, names, false))
		if err != nil {
			t.Fatal(err)
		}
		if reason != "" || set != "v5.0.0" {
			t.Errorf("%s matched %q with reason %q, want v5.0.0", v, set, reason)
		}
	}
}

func TestEveryReadChiV1ReleaseIsWoven(t *testing.T) {
	for _, v := range chiV1Read {
		for _, race := range []bool{false, true} {
			res, in := weaveOf(t, v, race, nil)
			if res.Reason != "" {
				t.Fatalf("%s race=%t: %s", v, race, res.Reason)
			}
			edited := 0
			for _, i := range in.Files {
				if res.Args[i] != in.Args[i] {
					edited++
				}
			}
			want := 4
			if race {
				want = 5
			}
			if added := res.Args[len(in.Args):]; edited != 3 || len(added) != want {
				t.Errorf("%s race=%t: %d files edited, %d added", v, race, edited, len(added))
			}
		}
	}
}

func TestEveryReadChiV1ReleaseCompilesUnderItsGoDirective(t *testing.T) {
	for _, v := range chiV1Read {
		for _, race := range []bool{false, true} {
			args := []string{"build", "-o", os.DevNull}
			if race {
				args = append(args, "-race")
			}
			cmd := exec.Command("go", append(args, ".")...)
			cmd.Dir = wovenModule(t, v, race)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%s race=%t: %v\n%s", v, race, err, out)
			}
		}
	}
}

func TestAnUnreadChiV1ReleaseIsStampedWithTheDeclarationThatDiffered(t *testing.T) {
	want := map[string]string{
		"v1.5.0":              "the body of type Context in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5",
		"v1.5.1":              "the body of Mux.ServeHTTP in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5",
		"v4.1.2+incompatible": "the body of type Context in chi does not match the one otherlode-go read for chi 1.5.2 to 1.5.5",
	}
	unread := chiUnread(t)
	if !slices.Contains(unread, "v4.1.2+incompatible") {
		t.Fatalf("the module cache holds no chi v4.1.2+incompatible: %v", unread)
	}
	for _, v := range unread {
		t.Run(v, func(t *testing.T) {
			res, in := weaveOf(t, v, false, nil)
			if w, ok := want[v]; ok && res.Reason != w {
				t.Fatalf("reason %q, want %q", res.Reason, w)
			}
			if !strings.HasSuffix(res.Reason, " chi 1.5.2 to 1.5.5") {
				t.Fatalf("reason %q", res.Reason)
			}
			for _, i := range in.Files {
				if res.Args[i] != in.Args[i] {
					t.Errorf("%s was edited", in.Args[i])
				}
			}
			checkStamp(t, res, in)
			t.Logf("%s: %s", v, res.Reason)
		})
	}
}

func TestChiV1SourceOfAnotherSetIsRefused(t *testing.T) {
	for _, v := range []string{"v5.0.1", "v5.3.0", "v5.5.0"} {
		t.Run(v, func(t *testing.T) {
			dir, names := releaseFiles(t, v)
			in := input(t, dir, names, false)
			in.Args[1], in.Path = Path1, Path1
			res, err := Weave(in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(res.Reason, "otherlode-go read for chi 1.5.2 to 1.5.5") {
				t.Fatalf("reason %q", res.Reason)
			}
			for _, i := range in.Files {
				if res.Args[i] != in.Args[i] {
					t.Errorf("%s was edited", in.Args[i])
				}
			}
			checkStamp(t, res, in)
		})
	}
}

func TestChiV1WithAChangedBodyNamesTheFunction(t *testing.T) {
	res, in := weaveOf(t, "v1.5.5", false, replaceIn(t, "mux.go", "return mx.tree.InsertRoute(method, pattern, h)\n", "return mx.tree.InsertRoute(method, pattern, h) //\n"))
	if !strings.Contains(res.Reason, "Mux.handle") || !strings.Contains(res.Reason, "does not match") {
		t.Fatalf("reason %q", res.Reason)
	}
	checkStamp(t, res, in)
}

func TestChiV1InACoverBuildOrWithoutAnImportIsNamed(t *testing.T) {
	dir, names := releaseFiles(t, "v1.5.5")
	in := inputOf(t, "v1.5.5", dir, names, false)
	in.Imports = func(p string) bool { return p != "sync" }
	res, err := Weave(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "chi does not import sync") {
		t.Fatalf("reason %q", res.Reason)
	}
	covered := slices.Clone(names)
	for i, n := range covered {
		to := strings.TrimSuffix(n, ".go") + ".cover.go"
		if err := os.Rename(filepath.Join(dir, n), filepath.Join(dir, to)); err != nil {
			t.Fatal(err)
		}
		covered[i] = to
	}
	res, err = Weave(inputOf(t, "v1.5.5", dir, covered, false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Reason, "chi was compiled in a cover build") {
		t.Fatalf("reason %q", res.Reason)
	}
}
