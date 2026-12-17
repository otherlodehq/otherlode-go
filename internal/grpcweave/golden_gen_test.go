package grpcweave

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/fwweave"
)

func TestWriteGolden(t *testing.T) {
	if os.Getenv("OTHERLODE_WRITE_GOLDEN") == "" {
		t.Skip("set OTHERLODE_WRITE_GOLDEN=1 and OTHERLODE_GRPC_ROOTSRC to rewrite golden")
	}
	type group struct {
		first, last string
		versions    []string
		bodies      map[string][]byte
	}
	var groups []*group
	var prev [sha256.Size]byte
	for _, v := range rootVersions(t) {
		dir, names := rootFiles(t, v)
		in := input(t, dir, names, false)
		decls := map[string][]byte{}
		for _, i := range in.Files {
			src, err := os.ReadFile(in.Args[i])
			if err != nil {
				t.Fatal(err)
			}
			ds, err := fwweave.Declarations(in.Args[i], src)
			if err != nil {
				t.Fatal(err)
			}
			for k, span := range ds {
				decls[k] = src[span[0]:span[1]]
			}
		}
		h := sha256.New()
		bodies := map[string][]byte{}
		for _, k := range read {
			h.Write([]byte(k + "\x00"))
			if b, ok := decls[k]; ok {
				bodies[k] = b
				h.Write(b)
			}
			h.Write([]byte{1})
		}
		var sum [sha256.Size]byte
		copy(sum[:], h.Sum(nil))
		if len(groups) > 0 && sum == prev {
			groups[len(groups)-1].last = v
			groups[len(groups)-1].versions = append(groups[len(groups)-1].versions, v)
			continue
		}
		prev = sum
		groups = append(groups, &group{v, v, []string{v}, bodies})
	}
	root := "golden"
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		name := g.first
		if g.last != g.first {
			name += "-" + g.last
		}
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for k, b := range g.bodies {
			if err := os.WriteFile(filepath.Join(dir, fwweave.GoldenName(k)), b, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, v := range g.versions {
			wdir, names := rootFiles(t, v)
			in := input(t, wdir, names, false)
			srcs := make([][]byte, len(in.Files))
			locs := map[string]located{}
			for n, i := range in.Files {
				srcs[n], _ = os.ReadFile(in.Args[i])
				ds, _ := fwweave.Declarations(in.Args[i], srcs[n])
				for k, span := range ds {
					locs[k] = located{n, span}
				}
			}
			for _, race := range []bool{false, true} {
				if _, reason := placeEdits(race, srcs, locs); reason != "" {
					t.Fatalf("%s race=%t: %s", v, race, reason)
				}
			}
			callers, sites, reason := analyze(in, srcs, "")
			if reason != "" {
				t.Fatalf("%s: %s", v, reason)
			}
			for f, list := range map[string][]string{"callers.txt": callers, "sites.txt": sites} {
				out := []byte(strings.Join(list, "\n") + "\n")
				path := filepath.Join(dir, f)
				if old, err := os.ReadFile(path); err == nil && string(old) != string(out) {
					t.Fatalf("%s differs inside the set %s: %s", f, name, v)
				}
				if err := os.WriteFile(path, out, 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	for _, g := range groups {
		t.Logf("set %s..%s", g.first, g.last)
	}
}
