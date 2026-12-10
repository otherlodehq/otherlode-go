package main

import (
	"slices"
	"testing"
)

func TestListFlags(t *testing.T) {
	got := listFlags([]string{"-o", "app", "-tags", "a,b", "--mod=vendor", "-modfile=x.mod", "-race", ".", "-args", "-tags=no"})
	if want := []string{"-tags=a,b", "-mod=vendor", "-modfile=x.mod"}; !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestGoArgs(t *testing.T) {
	for _, c := range []struct {
		self string
		args []string
		want []string
	}{
		{"/bin/ol", []string{"-o", "app", "."}, []string{"build", "-toolexec=/bin/ol", "-o", "app", "."}},
		{"/bin/ol", []string{"-C", "sub", "."}, []string{"build", "-C", "sub", "-toolexec=/bin/ol", "."}},
		{"/bin/ol", []string{"-C=sub", "."}, []string{"build", "-C=sub", "-toolexec=/bin/ol", "."}},
		{"/my tools/ol", nil, []string{"build", `-toolexec="/my tools/ol"`}},
		{`C:\my tools\ol.exe`, nil, []string{"build", `-toolexec="C:\my tools\ol.exe"`}},
		{`/a"b/ol`, nil, []string{"build", `-toolexec='/a"b/ol'`}},
	} {
		got, err := goArgs("build", c.self, c.args)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%q %q: got %q, %v", c.self, c.args, got, err)
		}
	}
	if _, err := goArgs("build", `/a"b'c`, nil); err == nil {
		t.Error("both quotes accepted")
	}
}
