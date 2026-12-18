package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheStaticBaselineSettingWarnsAndChangesNoBuild(t *testing.T) {
	dir := fixture(t, "basic")
	rules := "OTHERLODE_INCLUDE_PACKAGES=example.com/basic"
	read := func() []byte {
		b, err := os.ReadFile(filepath.Join(dir, "app"))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if out := buildWith(t, dir, []string{rules}, "build", "-o", "app", "."); out != "" {
		t.Fatalf("a build without the setting printed %q", out)
	}
	want := read()
	for _, tc := range []struct{ value, printed string }{
		{"true", "true"}, {" TRUE ", "TRUE"}, {"maybe", "maybe"}, {"false", ""}, {" False ", ""}, {"", ""},
	} {
		out := buildWith(t, dir, []string{rules, "OTHERLODE_STATIC_BASELINE_ENABLED=" + tc.value}, "build", "-o", "app", ".")
		wantOut := ""
		if tc.printed != "" {
			wantOut = "otherlode-go: warning: OTHERLODE_STATIC_BASELINE_ENABLED is '" + tc.printed + "', but this release of otherlode-go has no static baseline, so the build links none\n"
		}
		if out != wantOut {
			t.Errorf("%q: printed %q, want %q", tc.value, out, wantOut)
		}
		if !bytes.Equal(read(), want) {
			t.Errorf("%q: the binary differs from a build without the setting", tc.value)
		}
	}
	out := buildWith(t, dir, []string{rules, "OTHERLODE_STATIC_BASELINE_ENABLED=true"}, "test", "-v", ".")
	if strings.Contains(out, "STATIC_BASELINE") {
		t.Errorf("otherlode-go test printed %q", out)
	}
}
