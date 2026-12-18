package gomod

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type editJSON struct {
	Module    *struct{ Path string }
	Go        string
	Toolchain string
	GoDebug   []struct{ Key, Value string }
	Require   []struct {
		Path, Version string
		Indirect      bool
	}
	Exclude []struct{ Path, Version string }
	Replace []struct {
		Old, New struct{ Path, Version string }
	}
	Retract []struct{ Low, High string }
	Tool    []struct{ Path string }
	Ignore  []struct{ Path string }
}

type oracle struct {
	t   *testing.T
	dir string
}

func newOracle(t *testing.T) *oracle {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go command not found")
	}
	return &oracle{t: t, dir: t.TempDir()}
}

func (o *oracle) edit(data []byte) (*editJSON, string) {
	o.t.Helper()
	path := filepath.Join(o.dir, "go.mod")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		o.t.Fatal(err)
	}
	cmd := exec.Command("go", "mod", "edit", "-json", path)
	cmd.Dir = o.dir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, strings.TrimSpace(stderr.String())
	}
	var j editJSON
	if err := json.Unmarshal(stdout.Bytes(), &j); err != nil {
		o.t.Fatalf("go mod edit -json output: %v\n%s", err, stdout.Bytes())
	}
	return &j, ""
}

func normalized(f *File) *File {
	g := *f
	g.Exclude = nil
	seenX := map[Exclude]bool{}
	for _, x := range f.Exclude {
		if !seenX[x] {
			seenX[x] = true
			g.Exclude = append(g.Exclude, x)
		}
	}
	seenR := map[[2]string]bool{}
	var rev []Replace
	for i := len(f.Replace) - 1; i >= 0; i-- {
		r := f.Replace[i]
		k := [2]string{r.OldPath, r.OldVersion}
		if !seenR[k] {
			seenR[k] = true
			rev = append(rev, r)
		}
	}
	g.Replace = nil
	for i := len(rev) - 1; i >= 0; i-- {
		g.Replace = append(g.Replace, rev[i])
	}
	g.Tool = dedup(f.Tool)
	g.Ignore = dedup(f.Ignore)
	return &g
}

func dedup(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func fromJSON(j *editJSON) *File {
	f := &File{Go: j.Go, Toolchain: j.Toolchain}
	if j.Module != nil {
		f.Module = j.Module.Path
	}
	for _, g := range j.GoDebug {
		f.Godebug = append(f.Godebug, Godebug{g.Key, g.Value})
	}
	for _, r := range j.Require {
		f.Require = append(f.Require, Require{r.Path, r.Version, r.Indirect})
	}
	for _, x := range j.Exclude {
		f.Exclude = append(f.Exclude, Exclude{x.Path, x.Version})
	}
	for _, r := range j.Replace {
		f.Replace = append(f.Replace, Replace{r.Old.Path, r.Old.Version, r.New.Path, r.New.Version})
	}
	for _, r := range j.Retract {
		f.Retract = append(f.Retract, Retract{r.Low, r.High})
	}
	for _, x := range j.Tool {
		f.Tool = append(f.Tool, x.Path)
	}
	for _, x := range j.Ignore {
		f.Ignore = append(f.Ignore, x.Path)
	}
	return f
}

type outcome int

const (
	bothAccept outcome = iota
	bothReject
	stricter
)

func (o *oracle) compare(name string, data []byte) outcome {
	o.t.Helper()
	j, msg := o.edit(data)
	got, err := Parse(data)
	switch {
	case j == nil && err == nil:
		o.t.Errorf("%s: go command rejects (%s), Parse accepts", name, firstLine(msg))
		return bothAccept
	case j == nil:
		return bothReject
	case err != nil && IsPostParse(err):
		return stricter
	case err != nil:
		o.t.Errorf("%s: go command accepts, Parse rejects: %v", name, err)
		return bothReject
	}
	want := fromJSON(j)
	if !reflect.DeepEqual(normalized(got), want) {
		o.t.Errorf("%s: mismatch\n got  %+v\n want %+v", name, normalized(got), want)
	}
	return bothAccept
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

func goEnv(name string) (string, error) {
	out, err := exec.Command("go", "env", name).Output()
	return strings.TrimSpace(string(out)), err
}

func reflectEqual(a, b any) bool { return reflect.DeepEqual(a, b) }
