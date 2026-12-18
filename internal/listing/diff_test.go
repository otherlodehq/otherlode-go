package listing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/importer"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"go.otherlode.dev/go/internal/weave"
)

type listed struct {
	ImportPath string
	Name       string
	Dir        string
	GoFiles    []string
	CgoFiles   []string
	ImportMap  map[string]string
	Export     string
	DepOnly    bool
	Module     *struct{ GoVersion string }
	Error      *struct{ Err string }
}

func goList(t *testing.T) []listed {
	t.Helper()
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "list", "-e", "-export", "-deps", "-json=ImportPath,Name,Dir,GoFiles,CgoFiles,ImportMap,Export,DepOnly,Module,Error", "std", "cmd", "./...")
	cmd.Dir = "../.."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	var all []listed
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listed
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		all = append(all, p)
	}
	return all
}

func toolchainLang() string {
	return strings.Join(strings.SplitN(strings.TrimPrefix(runtime.Version(), "go"), ".", 3)[:2], ".")
}

func weaveListed(p listed, byPath map[string]listed) (res *weave.Result, inputs []File, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("weave panic: %v", r)
		}
	}()
	files := slices.Clone(p.GoFiles)
	slices.Sort(files)
	var in []weave.Input
	for _, f := range files {
		name := filepath.Join(p.Dir, f)
		src, rerr := os.ReadFile(name)
		if rerr != nil {
			return nil, nil, rerr
		}
		in = append(in, weave.Input{Name: name, Src: src})
		inputs = append(inputs, File{Name: name, Src: src})
	}
	lang := "go" + toolchainLang()
	if p.Module != nil && p.Module.GoVersion != "" {
		lang = "go" + p.Module.GoVersion
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if m, ok := p.ImportMap[path]; ok {
			path = m
		}
		d, ok := byPath[path]
		if !ok || d.Export == "" {
			return nil, fmt.Errorf("no export data for %q", path)
		}
		return os.Open(d.Export)
	})
	res, err = weave.Weave(in, weave.Options{Path: p.ImportPath, GoVersion: lang, Fset: fset, Importer: imp})
	return res, inputs, err
}

func TestDifferentialAgainstWeave(t *testing.T) {
	if testing.Short() {
		t.Skip("compares every package of the standard library and of this module with the weave")
	}
	all := goList(t)
	byPath := map[string]listed{}
	for _, p := range all {
		byPath[p.ImportPath] = p
	}
	var compared, unreadableN, skipped, probesN, extras int
	reasons := map[string]int{}
	skips := map[string]int{}
	var mismatches []string
	seen := map[string]bool{}
	for _, p := range all {
		if p.DepOnly || seen[p.ImportPath] {
			continue
		}
		seen[p.ImportPath] = true
		switch {
		case p.Error != nil:
			skips["go list error"]++
			skipped++
			continue
		case len(p.CgoFiles) > 0:
			skips["cgo package"]++
			skipped++
			continue
		case len(p.GoFiles) == 0 || p.ImportPath == "unsafe":
			skips["no Go files"]++
			skipped++
			continue
		}
		res, inputs, err := weaveListed(p, byPath)
		if err != nil {
			skips["the weave fails: "+firstLine(err.Error(), 60)]++
			skipped++
			continue
		}
		resolve := func(path string) (string, string, bool) {
			if m, ok := p.ImportMap[path]; ok {
				path = m
			}
			d, ok := byPath[path]
			return path, d.Name, ok && d.Name != ""
		}
		got, why := Render(p.ImportPath, inputs, resolve)
		compared++
		if why != "" {
			if strings.HasPrefix(why, "internal error") {
				mismatches = append(mismatches, p.ImportPath+": "+why)
			}
			unreadableN++
			reasons[generalise(why)]++
			t.Logf("unreadable %s: %s", p.ImportPath, why)
			continue
		}
		for _, c := range got.Classes {
			probesN += len(c.Probes)
		}
		weaved := map[string]int{}
		for _, c := range res.Manifest.Classes {
			weaved[c.Name] = len(c.Packages)
		}
		for _, c := range got.Classes {
			if len(c.Packages) > weaved[c.Name] {
				extras++
			}
		}
		if d := differences(res.Manifest, got); len(d) > 0 {
			mismatches = append(mismatches, p.ImportPath+":\n\t"+strings.Join(d, "\n\t"))
		}
	}
	t.Logf("%s: compared %d packages (%d probes), %d unreadable (%.2f%%), skipped %d", runtime.Version(), compared, probesN, unreadableN, 100*float64(unreadableN)/float64(max(compared, 1)), skipped)
	t.Logf("%d classes name a package that only a function literal the weave drops names", extras)
	for _, m := range sortedCounts(reasons) {
		t.Logf("unreadable reason %s", m)
	}
	for _, m := range sortedCounts(skips) {
		t.Logf("skipped %s", m)
	}
	for _, m := range mismatches {
		t.Errorf("mismatch in %s", m)
	}
	if compared == 0 || float64(unreadableN) > 0.01*float64(compared) {
		t.Errorf("%d of %d packages are unreadable, over 1%%", unreadableN, compared)
	}
}

func firstLine(s string, n int) string {
	s, _, _ = strings.Cut(s, "\n")
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func generalise(why string) string {
	f := strings.Fields(why)
	for i, w := range f {
		if strings.ContainsAny(w, "/.:") || strings.HasSuffix(w, ".go") {
			f[i] = "_"
		}
	}
	return strings.Join(f, " ")
}

func sortedCounts(m map[string]int) []string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%5d  %s", v, k))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}
